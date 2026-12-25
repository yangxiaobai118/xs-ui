package sub

import (
	"net/http"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

const subPageVLESSID = "11111111-2222-4333-8444-555555555555"

func addSubPageMTProto(t *testing.T, subID string) {
	t.Helper()
	db := database.GetDB()
	var client model.ClientRecord
	if err := db.Where("sub_id = ?", subID).First(&client).Error; err != nil {
		t.Fatalf("load client: %v", err)
	}
	if err := db.Model(&client).UpdateColumn("secret", mtprotoTestSecret).Error; err != nil {
		t.Fatalf("set client secret: %v", err)
	}
	inbound := &model.Inbound{
		UserId: 1, Tag: "page-mtproto", Port: 8443, Protocol: model.MTProto, Enable: true,
		Settings: `{"fakeTlsDomain":"www.cloudflare.com","clients":[{"email":"` + client.Email + `","enable":true,"subId":"` + subID + `","secret":"` + mtprotoTestSecret + `"}]}`,
	}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatalf("create MTProto inbound: %v", err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatalf("attach MTProto inbound: %v", err)
	}
}

// A browser carries no X-HWID, so a device-limited page must not disclose configs.
func TestSubPageWithholdsConfigsUnderDeviceLimit(t *testing.T) {
	router, subID := initHwidSubRouter(t, 1, WithSUBEncryption(false))

	rec := requestSub(t, router, http.MethodGet, "/sub/"+subID, "", "text/html")
	if rec.Code != http.StatusOK {
		t.Fatalf("sub page = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), subPageVLESSID) {
		t.Fatalf("device-limited page leaked the VLESS config: %s", rec.Body.String())
	}
}

func TestSubPageManualImportOptInKeepsOnlyHandImportedConfigs(t *testing.T) {
	router, subID := initHwidSubRouter(t, 1, WithSUBEncryption(false))
	addSubPageMTProto(t, subID)
	if err := database.GetDB().Create(&model.Setting{Key: "subHwidManualImportOnPage", Value: "true"}).Error; err != nil {
		t.Fatalf("enable manual import: %v", err)
	}

	rec := requestSub(t, router, http.MethodGet, "/sub/"+subID, "", "text/html")
	if rec.Code != http.StatusOK {
		t.Fatalf("sub page = %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, subPageVLESSID) {
		t.Fatalf("manual-import page leaked the VLESS config: %s", body)
	}
	if !strings.Contains(body, "tg://proxy") {
		t.Fatalf("manual-import page lost the MTProto config: %s", body)
	}
}
