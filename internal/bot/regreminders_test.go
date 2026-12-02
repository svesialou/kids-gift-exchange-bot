package bot

import (
	"context"
	"testing"
	"time"

	"github.com/svesialou/kids-gift-exchange-bot/internal/config"
	"github.com/svesialou/kids-gift-exchange-bot/internal/domain"
	"github.com/svesialou/kids-gift-exchange-bot/internal/store"
	"github.com/svesialou/kids-gift-exchange-bot/internal/store/storetest"
)

func mustMinsk(t *testing.T) *time.Location {
	t.Helper()
	minsk, err := time.LoadLocation("Europe/Minsk")
	if err != nil {
		t.Fatal(err)
	}
	return minsk
}

func saveReminderUser(t *testing.T, st *store.Store, tgID int64, firstName string) store.User {
	t.Helper()
	ctx := context.Background()
	if err := st.SaveUser(ctx, store.User{TgID: tgID, FirstName: firstName, LastName: "L", Phone: "+375****4567", PVZAddress: "Минск"}); err != nil {
		t.Fatal(err)
	}
	u, err := st.UserByTG(ctx, tgID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func reminderBot(t *testing.T, st *store.Store, clock *time.Time, minsk *time.Location) (*Bot, *fakeTelegram) {
	t.Helper()
	api, tg := newFakeTelegram(t)
	cfg := config.Config{Location: minsk, AdminIDs: []int64{900},
		MorningHour: 10, EveningHour: 19, QuietHour: 22, StuckAfter: 96 * time.Hour}
	b := New(api, st, cfg)
	b.now = func() time.Time { return *clock }
	return b, tg
}

func tickReminders(t *testing.T, b *Bot, clock *time.Time, ctx context.Context, at time.Time) {
	t.Helper()
	*clock = at
	if err := b.tick(ctx); err != nil {
		t.Fatal(err)
	}
}

// manualOpen skips the bot-level window check: registration is already open, no schedule dates.
func manualOpen(t *testing.T, st *store.Store, id int64) store.Exchange {
	t.Helper()
	ctx := context.Background()
	ok, err := st.TransitionExchange(ctx, id, domain.ExchangeOpen, domain.ExchangeDraft)
	if err != nil || !ok {
		t.Fatalf("open: ok=%v err=%v", ok, err)
	}
	ex, err := st.ExchangeByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return ex
}

func TestRegistrationReminders(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	minsk := mustMinsk(t)
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, minsk)
	b, tg := reminderBot(t, st, &clock, minsk)

	saveReminderUser(t, st, 101, "Ольга")
	childOwner := saveReminderUser(t, st, 102, "Мария")
	// users.created_at is a second-precision DATETIME; the gap keeps old users strictly earlier than ex.CreatedAt.
	time.Sleep(1200 * time.Millisecond)
	aID, err := st.CreateExchange(ctx, store.ExchangeSchedule{Title: "Новый год", BudgetMin: 30,
		OrderDeadline: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), DeliveryDeadline: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	exA := manualOpen(t, st, aID)
	saveReminderUser(t, st, 103, "Анна")
	if err := st.AddChild(ctx, exA.ID, store.Child{ParentID: childOwner.ID, FirstName: "Kid", LastName: "L", Age: 5, Gender: "girl"}); err != nil {
		t.Fatal(err)
	}

	inviteA := "🎁 Ольга, идёт регистрация на «Новый год»! Если твоя семья ещё не с нами — присоединяйся по ссылке: https://t.me/test_bot?start=" + exA.InviteCode
	participantsA := "👥 Анна, ты зарегистрировался на «Новый год», но пока не добавил участников. Открой «Участники» в меню и добавь детей и взрослых, чтобы ваша семья участвовала."

	tickReminders(t, b, &clock, ctx, time.Date(2026, 11, 24, 12, 0, 0, 0, minsk))
	if got := tg.textsTo("101"); got != inviteA {
		t.Fatalf("old user text = %q, want %q", got, inviteA)
	}
	if got := tg.textsTo("103"); got != participantsA {
		t.Fatalf("late joiner text = %q, want %q", got, participantsA)
	}
	if got := tg.textsTo("102"); got != "" {
		t.Fatalf("child owner got %q, want nothing", got)
	}

	tickReminders(t, b, &clock, ctx, time.Date(2026, 11, 24, 12, 30, 0, 0, minsk))
	if got := tg.textsTo("101"); got != inviteA {
		t.Fatalf("same-day retick must not re-send, got %q", got)
	}

	tickReminders(t, b, &clock, ctx, time.Date(2026, 11, 24, 23, 0, 0, 0, minsk))
	if got := tg.textsTo("101"); got != inviteA {
		t.Fatalf("quiet hours must silence reminders, got %q", got)
	}
}

func TestRegistrationRemindersDeadline(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	minsk := mustMinsk(t)
	clock := time.Date(2027, 1, 14, 12, 0, 0, 0, minsk)
	b, tg := reminderBot(t, st, &clock, minsk)

	saveReminderUser(t, st, 201, "Пётр")
	// Real users' created_at (now) is far before the future opens date, so he lands in the invite audience.
	// The clock sits past the machine's real date on purpose: created_at must stay before opens.
	opens := time.Date(2027, 1, 13, 0, 0, 0, 0, time.UTC)
	closes := time.Date(2027, 1, 15, 11, 0, 0, 0, minsk)
	bID, err := b.NewExchange(ctx, Settings{Title: "Зимний обмен", BudgetMin: 30, RegistrationOpensAt: &opens, RegistrationClosesAt: &closes,
		OrderDeadline: time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC), DeliveryBy: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ChangeExchangeStatus(ctx, bID, "open"); err != nil {
		t.Fatal(err)
	}
	exB, err := st.ExchangeByID(ctx, bID)
	if err != nil {
		t.Fatal(err)
	}

	inviteB := "🎁 Пётр, идёт регистрация на «Зимний обмен»! Если твоя семья ещё не с нами — присоединяйся по ссылке: https://t.me/test_bot?start=" + exB.InviteCode + "\n\n⏳ Регистрация скоро закроется: осталось 1 день (до 15.01 11:00)."
	tickReminders(t, b, &clock, ctx, time.Date(2027, 1, 14, 12, 0, 0, 0, minsk))
	if got := tg.textsTo("201"); got != inviteB {
		t.Fatalf("deadline text = %q, want %q", got, inviteB)
	}
}
