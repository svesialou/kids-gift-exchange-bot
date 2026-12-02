package bot

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/svesialou/kids-gift-exchange-bot/internal/domain"
	"github.com/svesialou/kids-gift-exchange-bot/internal/store"
)

// registrationReminders nudges non-participants while registration is open,
// at most once per local day, in the same quiet hours as assignment reminders.
func (b *Bot) registrationReminders(ctx context.Context, ex store.Exchange, now time.Time) error {
	hour := now.In(b.policy.Location).Hour()
	if hour < b.policy.MorningHour || hour >= b.policy.QuietHour {
		return nil
	}
	// Schedule dates are DATE columns parsed at UTC midnight; good enough as a cutoff.
	openedAt := ex.CreatedAt
	if ex.RegistrationOpensAt != nil {
		openedAt = *ex.RegistrationOpensAt
	}
	l := now.In(b.policy.Location)
	dayStart := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, b.policy.Location).UTC()
	note := b.deadlineNote(ex, now)

	us, err := b.store.InviteReminderUsers(ctx, ex.ID, domain.RemindRegInvite, openedAt, dayStart)
	if err != nil {
		return err
	}
	for _, u := range us {
		if b.cfg.IsAdmin(u.TgID) {
			continue
		}
		text := b.tx("remind.reg_invite", "name", u.FirstName, "title", ex.Title, "invite_link", b.InviteLink(ex)) + note
		b.send(u.TgID, text, nil)
		if err := b.store.RecordReminderMessage(ctx, u.ID, string(domain.RemindRegInvite), text, now.UTC()); err != nil {
			slog.Warn("record registration reminder failed", "user_id", u.ID, "error", err)
		}
	}

	us, err = b.store.NoParticipantsReminderUsers(ctx, ex.ID, domain.RemindRegNoParticipants, openedAt, dayStart)
	if err != nil {
		return err
	}
	for _, u := range us {
		if b.cfg.IsAdmin(u.TgID) {
			continue
		}
		text := b.tx("remind.reg_participants", "name", u.FirstName, "title", ex.Title) + note
		b.send(u.TgID, text, nil)
		if err := b.store.RecordReminderMessage(ctx, u.ID, string(domain.RemindRegNoParticipants), text, now.UTC()); err != nil {
			slog.Warn("record registration reminder failed", "user_id", u.ID, "error", err)
		}
	}
	return nil
}

func (b *Bot) deadlineNote(ex store.Exchange, now time.Time) string {
	if ex.RegistrationClosesAt == nil {
		return ""
	}
	closes := *ex.RegistrationClosesAt
	if !closes.After(now) || closes.Sub(now) >= 7*24*time.Hour {
		return ""
	}
	// The closing day counts: 23h left is still "1 день".
	daysLeft := int(closes.Sub(now).Hours()/24) + 1
	return "\n\n" + b.tx("remind.reg_deadline", "days_left", daysText(daysLeft), "deadline", b.localDateTime(closes))
}

func daysText(days int) string {
	mod10, mod100 := days%10, days%100
	switch {
	case mod10 == 1 && mod100 != 11:
		return fmt.Sprintf("%d день", days)
	case mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14):
		return fmt.Sprintf("%d дня", days)
	}
	return fmt.Sprintf("%d дней", days)
}
