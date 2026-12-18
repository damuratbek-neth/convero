package tenants

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
)

type Seat string

const (
	Owner  Seat = "owner"
	Admin  Seat = "admin"
	Member Seat = "member"
)

type Audit struct {
	Actor       string
	Action      string
	WorkspaceID string
}

type member struct {
	WorkspaceID string
	RegionID    string
	Subject     string
	Email       string
	Seat        Seat
}

type invite struct {
	Token       string
	WorkspaceID string
	RegionID    string
	Email       string
	Seat        Seat
	Status      string
	InvitedBy   string
}

type grant struct {
	AgencyID string
	ClientID string
	RegionID string
	Subject  string
}

// Directory is the seat, invite, and agency-grant model.
// Invite, accept, revoke, and attach do not change Quota.
type Directory struct {
	mu          sync.Mutex
	members     []member
	invites     []invite
	grants      []grant
	audits      []Audit
	Quota       int
	ClientLimit int
}

func (d *Directory) Audits() []Audit {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Audit, len(d.audits))
	copy(out, d.audits)
	return out
}

func (d *Directory) AddMember(workspace, region, subject, email string, seat Seat) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.members = append(d.members, member{workspace, region, subject, email, seat})
}

func (d *Directory) Invite(actor, workspace, region, email string, seat Seat) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.canInvite(actor, workspace) {
		d.audits = append(d.audits, Audit{actor, "invite_refused", workspace})
		return "", errors.New("seat")
	}
	if seat != Owner && seat != Admin && seat != Member {
		return "", errors.New("seat")
	}
	token := newToken()
	d.invites = append(d.invites, invite{token, workspace, region, email, seat, "pending", actor})
	d.audits = append(d.audits, Audit{actor, "invite", workspace})
	return token, nil
}

func (d *Directory) Accept(token, subject string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.invites {
		item := &d.invites[i]
		if item.Token != token || item.Status != "pending" {
			continue
		}
		item.Status = "accepted"
		d.members = append(d.members, member{item.WorkspaceID, item.RegionID, subject, item.Email, item.Seat})
		d.audits = append(d.audits, Audit{subject, "accept", item.WorkspaceID})
		return nil
	}
	return errors.New("invite")
}

func (d *Directory) Revoke(actor, workspace, subject string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.canInvite(actor, workspace) {
		d.audits = append(d.audits, Audit{actor, "revoke_refused", workspace})
		return errors.New("seat")
	}
	for _, item := range d.members {
		if item.WorkspaceID == workspace && item.Subject == subject && item.Seat == Owner && d.owners(workspace) == 1 {
			d.audits = append(d.audits, Audit{actor, "owner_removal_refused", workspace})
			return errors.New("last owner")
		}
	}
	next := d.members[:0]
	for _, item := range d.members {
		if item.WorkspaceID == workspace && item.Subject == subject {
			continue
		}
		next = append(next, item)
	}
	d.members = next
	kept := d.grants[:0]
	for _, item := range d.grants {
		if item.Subject == subject && (item.ClientID == workspace || item.AgencyID == workspace) {
			continue
		}
		kept = append(kept, item)
	}
	d.grants = kept
	d.audits = append(d.audits, Audit{actor, "revoke", workspace})
	return nil
}

func (d *Directory) Attach(actor, agency, client, region, subject string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.canInvite(actor, agency) {
		d.audits = append(d.audits, Audit{actor, "attach_refused", agency})
		return errors.New("seat")
	}
	if d.clientCount(agency) >= d.ClientLimit {
		d.audits = append(d.audits, Audit{actor, "attach_refused", agency})
		return errors.New("quota")
	}
	d.grants = append(d.grants, grant{agency, client, region, subject})
	d.audits = append(d.audits, Audit{actor, "attach", client})
	return nil
}

func (d *Directory) Visible(subject string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	seen := map[string]struct{}{}
	var out []string
	for _, item := range d.members {
		if item.Subject == subject {
			if _, ok := seen[item.WorkspaceID]; !ok {
				seen[item.WorkspaceID] = struct{}{}
				out = append(out, item.WorkspaceID)
			}
		}
	}
	for _, item := range d.grants {
		if item.Subject == subject {
			if _, ok := seen[item.ClientID]; !ok {
				seen[item.ClientID] = struct{}{}
				out = append(out, item.ClientID)
			}
		}
	}
	return out
}

func (d *Directory) SeatOf(subject, workspace string) Seat {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, item := range d.members {
		if item.Subject == subject && item.WorkspaceID == workspace {
			return item.Seat
		}
	}
	return ""
}

func (d *Directory) canInvite(actor, workspace string) bool {
	for _, item := range d.members {
		if item.Subject == actor && item.WorkspaceID == workspace && (item.Seat == Owner || item.Seat == Admin) {
			return true
		}
	}
	return false
}

func (d *Directory) owners(workspace string) int {
	count := 0
	for _, item := range d.members {
		if item.WorkspaceID == workspace && item.Seat == Owner {
			count++
		}
	}
	return count
}

func (d *Directory) clientCount(agency string) int {
	count := 0
	seen := map[string]struct{}{}
	for _, item := range d.grants {
		if item.AgencyID != agency {
			continue
		}
		if _, ok := seen[item.ClientID]; ok {
			continue
		}
		seen[item.ClientID] = struct{}{}
		count++
	}
	return count
}

func ClientLimit(tierCents int) int {
	switch tierCents {
	case 12900:
		return 1
	case 34900:
		return 5
	default:
		return 0
	}
}

func newToken() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	sum := sha256.Sum256(buf[:])
	return hex.EncodeToString(sum[:8])
}
