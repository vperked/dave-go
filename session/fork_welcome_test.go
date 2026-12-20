package session

// Fork: regression tests for the Welcome that names the channel's group
// while this session holds a group of its own under the same ID
// (https://github.com/thomas-vilte/dave-go/issues/67). See FORK.md.

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/disgoorg/godave"
	"github.com/thomas-vilte/mls-go"
)

const forkChannelID = 987654321

// newPeerGroupInChannel is newPeerGroupForExternalSender with the group ID
// Discord really uses: the channel ID as 8 bytes, big-endian, the same ID
// the session gives the group it makes itself.
func newPeerGroupInChannel(t *testing.T, botKP, externalSenderPackage []byte) (peer *mls.Client, groupID, welcome []byte) {
	t.Helper()

	ctx := context.Background()
	peer = peerWithIdentity(t, "987654321")
	peerKP, err := peer.FreshKeyPackageBytes(ctx)
	if err != nil {
		t.Fatalf("peer.FreshKeyPackageBytes: %v", err)
	}
	groupID, err = peer.CreateGroupWithExternalSender(ctx, binary.BigEndian.AppendUint64(nil, forkChannelID), peerKP, externalSenderPackage)
	if err != nil {
		t.Fatalf("CreateGroupWithExternalSender: %v", err)
	}
	_, welcome, err = peer.InviteMember(ctx, groupID, botKP)
	if err != nil {
		t.Fatalf("InviteMember: %v", err)
	}

	return peer, groupID, welcome
}

// checkJoinedFirstTime fails t unless the session joined the Welcome at
// the first try: no failed Welcome, no invalid_commit_welcome, no recovery
// and never degraded, in the peer's epoch (pending or, for transition 0,
// active).
func checkJoinedFirstTime(t *testing.T, s *Session, cb *invalidCountingCallbacks, peer *mls.Client, groupID []byte) {
	t.Helper()

	stats := s.Stats()
	if stats.WelcomesJoined != 1 || stats.WelcomesFailed != 0 || stats.RecoveryAttempts != 0 || stats.OwnGroupsReplaced != 1 {
		t.Fatalf("WelcomesJoined = %d, WelcomesFailed = %d, RecoveryAttempts = %d, OwnGroupsReplaced = %d, want 1, 0, 0 and 1",
			stats.WelcomesJoined, stats.WelcomesFailed, stats.RecoveryAttempts, stats.OwnGroupsReplaced)
	}
	if invalid := cb.invalid.Load(); invalid != 0 {
		t.Fatalf("invalid_commit_welcome sent %d times, want 0", invalid)
	}
	if since := s.State().DegradedSince; !since.IsZero() {
		t.Fatalf("session degraded since %v, want never", since)
	}
	wantEpoch, err := peer.Epoch(context.Background(), groupID)
	if err != nil {
		t.Fatalf("peer.Epoch: %v", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	// Transition 0 activates the epoch at once; any other waits for
	// execute_transition.
	epoch := s.pendingEpoch
	if epoch == nil {
		epoch = s.activeEpoch
	}
	if epoch == nil || epoch.id != wantEpoch || string(epoch.groupID) != string(groupID) {
		t.Fatalf("epoch = %+v, want epoch %d of group %x", epoch, wantEpoch, groupID)
	}
	if string(s.groupID) != string(groupID) {
		t.Fatalf("group = %x, want the Welcome's %x", s.groupID, groupID)
	}
}

// Joining a channel whose call is already encrypted: op 25 makes the
// session's own group for the channel, then op 30 brings the call's
// Welcome for the same group ID. The session takes the Welcome's group
// at once, instead of failing it and waiting for Discord to send another.
func TestFork_WelcomeOverOwnChannelGroup(t *testing.T) {
	cb := &invalidCountingCallbacks{}
	s := New("123456789", cb)
	closeAtCleanup(t, s)
	s.SetChannelID(forkChannelID)
	s.OnSelectProtocolAck(1)
	botKP := cb.lastKeyPackage()
	externalSenderPackage := buildExternalSenderPackage(t)
	s.OnDaveMLSExternalSenderPackage(externalSenderPackage)
	s.mu.RLock()
	own := len(s.groupID) > 0
	s.mu.RUnlock()
	if !own {
		t.Fatal("op 25 didn't make the session's own group: the test no longer covers the collision")
	}

	peer, groupID, welcome := newPeerGroupInChannel(t, botKP, externalSenderPackage)
	s.OnDaveMLSWelcome(0, welcome)

	checkJoinedFirstTime(t, s, cb, peer, groupID)
	// The session is in the peer's group, not a copy of its own: both
	// hold the same epoch secrets.
	got, err := s.EpochAuthenticator(context.Background())
	if err != nil {
		t.Fatalf("EpochAuthenticator: %v", err)
	}
	want, err := peer.EpochAuthenticator(context.Background(), groupID)
	if err != nil {
		t.Fatalf("peer.EpochAuthenticator: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("epoch authenticator %x, the peer's is %x", got, want)
	}
}

// TestOnDaveMLSWelcome_AfterOwnCommit with the channel's group ID: the
// session committed proposals in its own group, then another member's
// commit won and its Welcome arrives for the same ID.
func TestFork_WelcomeAfterOwnCommitInChannelGroup(t *testing.T) {
	cb := &invalidCountingCallbacks{}
	s := New("123456789", cb)
	closeAtCleanup(t, s)
	externalSenderPackage, extPriv := buildExternalSenderPackageWithKey(t)
	s.SetChannelID(forkChannelID)
	s.OnSelectProtocolAck(1)
	botKP := cb.lastKeyPackage()
	s.OnDaveMLSExternalSenderPackage(externalSenderPackage)
	s.OnDavePrepareTransition(0, 1)
	for _, joiner := range []string{"222222222", "333333333"} {
		s.AddUser(godave.UserID(joiner))
		s.OnDaveMLSProposals(buildProposalBatch(addProposalBytesForUser(t, s, extPriv, joiner)))
	}
	s.mu.RLock()
	committed := len(s.pendingCommitBytes) > 0
	s.mu.RUnlock()
	if !committed {
		t.Fatal("the session didn't commit: the test no longer covers a Welcome after its own commit")
	}

	peer, groupID, welcome := newPeerGroupInChannel(t, botKP, externalSenderPackage)
	s.OnDaveMLSWelcome(1, welcome)

	checkJoinedFirstTime(t, s, cb, peer, groupID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.pendingCommitBytes) != 0 || len(s.proposalQueue) != 0 {
		t.Fatalf("%d bytes of our commit and %d queued batches left after the Welcome", len(s.pendingCommitBytes), len(s.proposalQueue))
	}
}
