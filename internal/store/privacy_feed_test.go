package store

import (
	"context"
	"testing"
)

func TestLocalUserIDsExcludesRemoteAndDeactivated(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	local, _ := st.CreateUser(ctx, "local", "local@example.test", "hash", false)
	remote, _ := st.CreateUser(ctx, "remote", "remote@example.test", "hash", false)
	gone, _ := st.CreateUser(ctx, "gone", "gone@example.test", "hash", false)

	if _, err := st.DB.ExecContext(ctx, `UPDATE users SET remote_actor='https://remote.test/users/remote' WHERE id=?`, remote.ID); err != nil {
		t.Fatal(err)
	}
	at := Now()
	if err := st.SetDeactivated(ctx, gone.ID, &at); err != nil {
		t.Fatal(err)
	}

	ids := st.LocalUserIDs(ctx)
	set := map[int64]bool{}
	for _, id := range ids {
		set[id] = true
	}
	if !set[local.ID] {
		t.Fatal("active local user missing")
	}
	if set[remote.ID] {
		t.Fatal("remote actor included in local ids")
	}
	if set[gone.ID] {
		t.Fatal("deactivated user included in local ids")
	}
}

func TestFollowCreatesNoActivityForPendingOrApproved(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)

	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ApproveFollow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM activities WHERE type='follow'`).Scan(&n)
	if n != 0 {
		t.Fatalf("follow activities = %d, want 0", n)
	}
}
