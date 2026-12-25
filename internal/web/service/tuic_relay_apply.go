package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/tuic"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

type tuicRelayUpdate struct {
	update         *tuic.RelayUpdate
	previous, next *xray.InboundConfig
}

func finishTuicRelayUpdate(update *tuic.RelayUpdate, cfg *xray.InboundConfig) {
	if cfg == nil {
		update.Finish(0, nil, false)
		return
	}
	clients, err := tuicRelayClients(cfg)
	if err != nil {
		update.Finish(cfg.TuicInboundID, nil, false)
		return
	}
	emails := make([]string, 0, len(clients))
	for _, client := range clients {
		emails = append(emails, client.Email)
	}
	update.Finish(cfg.TuicInboundID, emails, true)
}

func tuicRelayClients(cfg *xray.InboundConfig) ([]tuic.RelayClient, error) {
	var settings struct {
		Clients []tuic.RelayClient `json:"clients"`
	}
	err := json.Unmarshal(cfg.Settings, &settings)
	return settings.Clients, err
}

func invalidateTuicRelayReadiness(cfg *xray.Config) {
	if cfg == nil {
		return
	}
	for _, inbound := range cfg.InboundConfigs {
		if inbound.TuicRelay {
			if gate := tuic.ManagedRelayGate(inbound.Port); gate != nil {
				gate.Invalidate(inbound.TuicInboundID)
			}
		}
	}
}

func publishTuicRelayReadiness(cfg *xray.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return publishTuicRelayBatch(ctx, cfg)
}

func publishTuicRelayBatch(ctx context.Context, cfg *xray.Config) error {
	invalidateTuicRelayReadiness(cfg)
	failures := make([]error, len(cfg.InboundConfigs))
	slots := make(chan struct{}, 4)
	var workers sync.WaitGroup
	for i := range cfg.InboundConfigs {
		inbound := &cfg.InboundConfigs[i]
		if !inbound.TuicRelay {
			continue
		}
		gate := tuic.ManagedRelayGate(inbound.Port)
		if gate == nil {
			continue
		}
		if err := validateTuicRelay(inbound); err != nil {
			failures[i] = fmt.Errorf("TUIC relay %s not ready: %w", inbound.Tag, err)
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			failures[i] = ctx.Err()
			continue
		}
		workers.Add(1)
		go func(index int, inbound *xray.InboundConfig, gate *tuic.RelayGate) {
			defer workers.Done()
			defer func() { <-slots }()
			failures[index] = publishTuicRelay(ctx, inbound, gate)
		}(i, inbound, gate)
	}
	workers.Wait()
	err := errors.Join(failures...)
	if err != nil {
		(&XrayService{}).SetToNeedReconcile()
	}
	return err
}

func publishTuicRelay(ctx context.Context, inbound *xray.InboundConfig, gate *tuic.RelayGate) error {
	update, err := gate.BeginUpdate(ctx)
	if err != nil {
		return fmt.Errorf("publish TUIC relay %s readiness: %w", inbound.Tag, err)
	}
	// Starting the child process returns before its listeners have bound.
	// Keep native sessions waiting until the relay really listens; it loaded its users as a whole.
	for {
		err = probeTuicRelay(ctx, inbound)
		if err == nil || ctx.Err() != nil {
			break
		}
		select {
		case <-time.After(20 * time.Millisecond):
		case <-ctx.Done():
		}
	}
	if err != nil {
		update.Finish(inbound.TuicInboundID, nil, false)
		return fmt.Errorf("TUIC relay %s not ready: %w", inbound.Tag, err)
	}
	finishTuicRelayUpdate(update, inbound)
	return nil
}

func unavailableTuicRepairs(cfg *xray.Config) []xray.InboundReplacement {
	var repairs []xray.InboundReplacement
	for i := range cfg.InboundConfigs {
		inbound := &cfg.InboundConfigs[i]
		if !inbound.TuicRelay {
			continue
		}
		gate := tuic.ManagedRelayGate(inbound.Port)
		if gate != nil && !gate.ReadyFor(inbound.TuicInboundID) {
			repairs = append(repairs, xray.InboundReplacement{Previous: inbound, Next: inbound})
		}
	}
	return repairs
}

func repairUnavailableTuicRelays(cfg *xray.Config, apiPort int) error {
	repairs := unavailableTuicRepairs(cfg)
	if len(repairs) == 0 {
		return nil
	}
	api := &xray.XrayAPI{}
	if err := api.Init(apiPort); err != nil {
		(&XrayService{}).SetToNeedReconcile()
		return err
	}
	defer api.Close()
	err := applyTuicRelayReplacementsFor(currentXrayProcess(), api, repairs)
	if err != nil {
		(&XrayService{}).SetToNeedReconcile()
	}
	return err
}

func applyTuicRelayReplacements(api *xray.XrayAPI, changes []xray.InboundReplacement) error {
	return applyTuicRelayReplacementsFor(nil, api, changes)
}

func applyTuicRelayReplacementsFor(process *xray.Process, api *xray.XrayAPI, changes []xray.InboundReplacement) error {
	var failures error
	for _, group := range groupTuicRelayChanges(changes) {
		failures = errors.Join(failures, applyTuicRelayGroupFor(process, api, group))
	}
	return failures
}

func validateTuicRelay(inbound *xray.InboundConfig) error {
	clients, err := tuicRelayClients(inbound)
	if err != nil {
		return err
	}
	if inbound.Protocol != "trojan" || string(inbound.Listen) != `"127.0.0.1"` {
		return errors.New("TUIC relay must be a Trojan inbound on loopback")
	}
	for _, client := range clients {
		if err := tuic.ValidateRelayEmail(client.Email); err != nil {
			return err
		}
		if client.Password != tuic.RelayPassword(client.Email) {
			return errors.New("TUIC relay does not use its client's own password")
		}
	}
	return nil
}

type tuicRelayTransaction struct{ states map[int]*tuicRelayUpdate }

func (t *tuicRelayTransaction) finish() {
	for _, state := range t.states {
		if state.update != nil {
			finishTuicRelayUpdate(state.update, state.next)
		}
	}
}

func (t *tuicRelayTransaction) rollback(process *xray.Process, api *xray.XrayAPI, changes []xray.InboundReplacement) error {
	reverse := make([]xray.InboundReplacement, 0, len(changes))
	for i := len(changes) - 1; i >= 0; i-- {
		reverse = append(reverse, xray.InboundReplacement{Previous: changes[i].Next, Next: changes[i].Previous})
	}
	err := replaceTuicRelaySetFor(process, api, reverse)
	for _, state := range t.states {
		state.next = state.previous
		if err != nil {
			state.next = nil
		}
	}
	return err
}

func applyTuicRelayGroupFor(process *xray.Process, api *xray.XrayAPI, changes []xray.InboundReplacement) error {
	transaction, err := stageTuicRelayGroupFor(process, api, changes)
	if transaction != nil {
		transaction.finish()
	}
	return err
}

func stageTuicRelayGroupFor(process *xray.Process, api *xray.XrayAPI, changes []xray.InboundReplacement) (*tuicRelayTransaction, error) {
	for _, change := range changes {
		if change.Next != nil {
			if err := validateTuicRelay(change.Next); err != nil {
				return nil, fmt.Errorf("TUIC relay %s update: %w", change.Next.Tag, err)
			}
		}
	}
	states := make(map[int]*tuicRelayUpdate)
	for _, change := range changes {
		for _, cfg := range []*xray.InboundConfig{change.Previous, change.Next} {
			if cfg != nil && states[cfg.Port] == nil {
				states[cfg.Port] = &tuicRelayUpdate{}
			}
		}
		if old := change.Previous; old != nil {
			if states[old.Port].previous == nil {
				states[old.Port].previous = old
			}
			states[old.Port].next = nil
		}
	}
	for _, change := range changes {
		if next := change.Next; next != nil {
			states[next.Port].next = next
		}
	}
	ports := make([]int, 0, len(states))
	for port := range states {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, port := range ports {
		gate := tuic.ManagedRelayGate(port)
		if gate == nil {
			continue
		}
		update, err := gate.BeginUpdate(ctx)
		if err != nil {
			for _, state := range states {
				if state.update != nil {
					state.update.Cancel()
				}
			}
			return nil, fmt.Errorf("pause TUIC relay: %w", err)
		}
		states[port].update = update
	}
	transaction := &tuicRelayTransaction{states: states}
	if err := replaceTuicRelaySetFor(process, api, changes); err != nil {
		rollbackErr := transaction.rollback(process, api, changes)
		return transaction, errors.Join(fmt.Errorf("TUIC relay update: %w", err), rollbackErr)
	}
	return transaction, nil
}

func sameTuicRelayShape(a, b *xray.InboundConfig) bool {
	return a != nil && b != nil && a.Tag == b.Tag && a.Port == b.Port && a.Protocol == b.Protocol &&
		string(a.Listen) == string(b.Listen)
}

func tuicRelayClientMap(cfg *xray.InboundConfig) map[string]tuic.RelayClient {
	clients, _ := tuicRelayClients(cfg)
	result := make(map[string]tuic.RelayClient, len(clients))
	for _, client := range clients {
		result[client.Email] = client
	}
	return result
}

// updateTuicRelayUsers changes a Trojan relay's users in place: xray-core 26.12.22 closes every
// connection of an inbound that is removed, so a user add/remove must not rebuild it.
func updateTuicRelayUsers(process *xray.Process, api *xray.XrayAPI, previous, next *xray.InboundConfig) (bool, error) {
	if !sameTuicRelayShape(previous, next) {
		return false, nil
	}
	oldClients := tuicRelayClientMap(previous)
	newClients := tuicRelayClientMap(next)
	changed := false
	for email := range oldClients {
		if nextClient, ok := newClients[email]; ok && nextClient.Password == oldClients[email].Password && nextClient.Level == oldClients[email].Level {
			continue
		}
		var confirm func()
		if process != nil {
			confirm = process.ConfirmUserRemoval(next.Tag, email)
		}
		if err := api.RemoveUser(next.Tag, email); err != nil && !xray.UserRemovalConfirmed(err) {
			return false, err
		}
		if confirm != nil {
			confirm()
		}
		changed = true
	}
	adding := false
	for email, client := range newClients {
		if oldClient, ok := oldClients[email]; ok && oldClient.Password == client.Password && oldClient.Level == client.Level {
			continue
		}
		adding = true
	}
	if adding && process != nil {
		// A lost response can hide an applied add, so record grants before the call.
		process.RecordServedInbound(next)
	}
	for email, client := range newClients {
		if oldClient, ok := oldClients[email]; ok && oldClient.Password == client.Password && oldClient.Level == client.Level {
			continue
		}
		if err := api.AddUser("trojan", next.Tag, map[string]any{
			"email": email, "password": client.Password, "level": client.Level,
		}); err != nil {
			return false, err
		}
		changed = true
	}
	if changed {
		if err := verifyTuicRelayUsers(api, next); err != nil {
			return false, err
		}
	}
	return true, nil
}

func replaceTuicRelaySetFor(process *xray.Process, api *xray.XrayAPI, changes []xray.InboundReplacement) error {
	rebuilt := make([]xray.InboundReplacement, 0, len(changes))
	for _, change := range changes {
		updated, err := updateTuicRelayUsers(process, api, change.Previous, change.Next)
		if err != nil {
			return err
		}
		if !updated {
			rebuilt = append(rebuilt, change)
		}
	}
	removed := make(map[string]bool)
	for _, change := range rebuilt {
		inbound := change.Previous
		if inbound == nil {
			inbound = change.Next
		}
		if inbound == nil || removed[inbound.Tag] {
			continue
		}
		if err := api.DelInbound(inbound.Tag); err != nil && !xray.IsMissingHandlerErr(err) {
			return err
		}
		if process != nil {
			process.ForgetInboundAuthorization(inbound.Tag)
		}
		removed[inbound.Tag] = true
	}
	for _, change := range rebuilt {
		if change.Next == nil {
			continue
		}
		raw, err := json.Marshal(change.Next)
		if err != nil {
			return err
		}
		if process != nil {
			process.RecordServedInbound(change.Next)
		}
		if err := api.AddInbound(raw); err != nil {
			return err
		}
		if err := verifyTuicRelay(api, change.Next); err != nil {
			return err
		}
	}
	return nil
}

func verifyTuicRelay(api *xray.XrayAPI, inbound *xray.InboundConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := probeTuicRelay(ctx, inbound); err != nil {
		return err
	}
	return verifyTuicRelayUsers(api, inbound)
}

func verifyTuicRelayUsers(api *xray.XrayAPI, inbound *xray.InboundConfig) error {
	clients, err := tuicRelayClients(inbound)
	if err != nil {
		return err
	}
	served, err := api.TrojanUsers(inbound.Tag)
	if err != nil {
		return err
	}
	for _, client := range clients {
		if served[client.Email] != client.Password {
			return errors.New("TUIC relay did not install every configured account")
		}
	}
	if len(served) != len(clients) {
		return errors.New("TUIC relay retained a removed account")
	}
	return nil
}

func probeTuicRelay(ctx context.Context, inbound *xray.InboundConfig) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(inbound.Port))
	refused, err := tuic.RelayRefusesStranger(ctx, addr)
	if err != nil {
		return err
	}
	if !refused {
		return errors.New("TUIC relay accepted an unknown account")
	}
	return nil
}
