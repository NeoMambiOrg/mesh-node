// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package dedup

import (
	"testing"
	"time"
)

func TestSeen_FirstFalseSecondTrue(t *testing.T) {
	d := New(time.Minute, 10)
	id := [16]byte{1, 2, 3}
	if d.Seen(id) {
		t.Errorf("first sighting should return false")
	}
	if !d.Seen(id) {
		t.Errorf("second sighting should return true (dup)")
	}
}

func TestSeen_ExpiresAfterTTL(t *testing.T) {
	d := New(10*time.Millisecond, 10)
	id := [16]byte{1}
	_ = d.Seen(id)
	time.Sleep(20 * time.Millisecond)
	if d.Seen(id) {
		t.Errorf("after TTL the id should be re-allowable")
	}
}
