package session

// Fork: the Welcome for a group this session already holds
// (https://github.com/thomas-vilte/dave-go/issues/67). See FORK.md.

import (
	"context"
	"encoding/binary"
	"fmt"
)

// dropOwnGroupLocked removes the group this session made itself for the
// channel from its MLS client, so a Welcome for the same group ID can be
// joined, and reports whether it did. DAVE names every channel's group
// after the channel, so the session's own group (op 25 makes it, whether
// or not it has committed in it since) and the call's are the same ID to
// mls-go, which refuses a second group with an ID it holds (RFC 9420
// §12.4.3).
//
// mls-go has no call that only forgets a group; LeaveGroup forgets it
// (its state and leaf keys) and returns a self-remove proposal, which is
// dropped here: the group was never the call's, so nobody is waiting for
// it. The pending key packages, which the Welcome is encrypted to, and the
// client's signature key stay. The active epoch keeps working: its keys
// were derived when it was built (rebuildEpochStateLocked). Must be called
// with the MLS lock held.
func (s *Session) dropOwnGroupLocked() bool {
	ids := [][]byte{s.groupID}
	if s.channelID != 0 {
		ids = append(ids, binary.BigEndian.AppendUint64(nil, uint64(s.channelID)))
	}
	for _, id := range ids {
		if len(id) == 0 {
			continue
		}
		if _, err := s.mlsClient.client.LeaveGroup(context.Background(), id); err != nil {
			s.logger.Debug("own group not dropped", "group_id", fmt.Sprintf("%x", id), "error", err)

			continue
		}
		s.logger.Debug("dropped own group for the Welcome's", "group_id", fmt.Sprintf("%x", id))
		s.stats.OwnGroupsReplaced++

		return true
	}

	return false
}
