package service

import "errors"

// ErrDatabaseRestoring is returned while a database restore is in progress.
var ErrDatabaseRestoring = errors.New("database restore in progress")

// BeginDatabaseWork returns a no-op admission guard for non-restore work.
func BeginDatabaseWork() (func(), bool) { return func() {}, true }
