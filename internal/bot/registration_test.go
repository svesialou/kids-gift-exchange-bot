package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/svesialou/kids-gift-exchange-bot/internal/config"
	"github.com/svesialou/kids-gift-exchange-bot/internal/store"
	"github.com/svesialou/kids-gift-exchange-bot/internal/store/storetest"
)

func startMessage(tgID int64, payload string) *tgbotapi.Message {
	text := "/start"
	if payload != "" {
		text += " " + payload
	}
	return &tgbotapi.Message{
		From:     &tgbotapi.User{ID: tgID},
		Text:     text,
		Entities: []tgbotapi.MessageEntity{{Type: "bot_command", Offset: 0, Length: 6}},
	}
}

func TestOnStartRegistersOnlyWithExchangeInviteLink(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	api, tg := newFakeTelegram(t)
	b := New(api, st, config.Config{Location: time.UTC, AdminIDs: []int64{900}})
	clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	id, err := b.NewExchange(ctx, testSettings("Новый год"))
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := b.NewExchange(ctx, testSettings("Ещё один"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ChangeExchangeStatus(ctx, id, "open"); err != nil {
		t.Fatal(err)
	}
	ex, err := st.ExchangeByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.ExchangeByID(ctx, otherID)
	if err != nil {
		t.Fatal(err)
	}
	if other.InviteCode == ex.InviteCode {
		t.Fatal("every exchange must have its own invite code")
	}

	const tgID = 200
	if err := b.handleMessage(ctx, startMessage(tgID, "")); err != nil {
		t.Fatal(err)
	}
	if err := b.handleMessage(ctx, startMessage(tgID, other.InviteCode)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tg.textsTo("200"), "открой бота по ссылке-приглашению") {
		t.Fatalf("wrong or missing invite code must not start registration: %q", tg.textsTo("200"))
	}

	if err := b.handleMessage(ctx, startMessage(tgID, ex.InviteCode)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tg.textsTo("200"), "Сначала зарегистрируемся") {
		t.Fatalf("the exchange's own invite code must start registration: %q", tg.textsTo("200"))
	}
	sess, err := st.Session(ctx, tgID)
	if err != nil || sess.State != stateRegFirst {
		t.Fatalf("registration session must start, got %+v %v", sess, err)
	}
}

func completeRegistration(t *testing.T, b *Bot, ctx context.Context, tgID int64) {
	t.Helper()
	msg := func(text string) *tgbotapi.Message {
		return &tgbotapi.Message{From: &tgbotapi.User{ID: tgID}, Text: text}
	}
	steps := []string{"Анна", "Иванова", "+375291234567", "Минск, ул. Ленина 1"}
	for _, s := range steps {
		if err := b.handleMessage(ctx, msg(s)); err != nil {
			t.Fatal(err)
		}
	}
}

func openExchangeForRegistration(t *testing.T, b *Bot, st *store.Store, ctx context.Context) (int64, string) {
	t.Helper()
	id, err := b.NewExchange(ctx, testSettings("Новый год"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ChangeExchangeStatus(ctx, id, "open"); err != nil {
		t.Fatal(err)
	}
	ex, err := st.ExchangeByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return id, ex.InviteCode
}

func TestRegistrationAsksIfUserJoinsAsParticipant(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	api, tg := newFakeTelegram(t)
	b := New(api, st, config.Config{Location: time.UTC, AdminIDs: []int64{900}})
	clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	id, err := b.NewExchange(ctx, testSettings("Новый год"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ChangeExchangeStatus(ctx, id, "open"); err != nil {
		t.Fatal(err)
	}
	ex, err := st.ExchangeByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	answer := func(tgID int64, text string) {
		t.Helper()
		if err := b.handleMessage(ctx, &tgbotapi.Message{From: &tgbotapi.User{ID: tgID}, Text: text}); err != nil {
			t.Fatal(err)
		}
	}

	const yesID, noID = 200, 201
	for _, tgID := range []int64{yesID, noID} {
		if err := b.handleMessage(ctx, startMessage(tgID, ex.InviteCode)); err != nil {
			t.Fatal(err)
		}
		completeRegistration(t, b, ctx, tgID)
		sess, err := st.Session(ctx, tgID)
		if err != nil || sess.State != stateRegSelf {
			t.Fatalf("after registration bot must ask about self participation, got %+v %v", sess, err)
		}
		if !strings.Contains(tg.textsTo(fmt.Sprint(tgID)), b.tx("reg.ask_self")) {
			t.Fatalf("self participation question must be sent: %q", tg.textsTo(fmt.Sprint(tgID)))
		}
	}

	user, err := st.UserByTG(ctx, yesID)
	if err != nil {
		t.Fatal(err)
	}
	answer(yesID, b.label("btn.self_yes"))
	sess, err := st.Session(ctx, yesID)
	if err != nil || sess.State != stateChildAge || sess.Data["first_name"] != "Анна" {
		t.Fatalf("«Да» must continue as participant with registration name prefilled, got %+v %v", sess, err)
	}
	answer(yesID, "30")
	answer(yesID, b.label("btn.female"))
	answer(yesID, b.label("btn.skip"))
	children, err := st.ChildrenOf(ctx, ex.ID, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 1 || children[0].FirstName != "Анна" || children[0].LastName != "Иванова" ||
		children[0].Age != 30 || children[0].Gender != "female" || children[0].Wishes != "" {
		t.Fatalf("answering yes must add the user as a participant, got %+v", children)
	}
	if sess, err = st.Session(ctx, yesID); err != nil || sess.State != "" {
		t.Fatalf("participant flow must clear the session, got %+v %v", sess, err)
	}

	answer(noID, b.label("btn.self_no"))
	noUser, err := st.UserByTG(ctx, noID)
	if err != nil {
		t.Fatal(err)
	}
	if children, err = st.ChildrenOf(ctx, ex.ID, noUser.ID); err != nil || len(children) != 0 {
		t.Fatalf("answering no must not add a participant, got %+v %v", children, err)
	}
	if sess, err = st.Session(ctx, noID); err != nil || sess.State != "" {
		t.Fatalf("answering no must clear the session, got %+v %v", sess, err)
	}
}

func TestCancelWordDuringStepIsFlowInput(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	api, tg := newFakeTelegram(t)
	b := New(api, st, config.Config{Location: time.UTC, AdminIDs: []int64{900}})
	clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	_, invite := openExchangeForRegistration(t, b, st, ctx)
	const tgID = 202
	if err := b.handleMessage(ctx, startMessage(tgID, invite)); err != nil {
		t.Fatal(err)
	}

	cancelWord := b.label("btn.cancel")
	msg := &tgbotapi.Message{From: &tgbotapi.User{ID: tgID}, Text: cancelWord}
	if err := b.handleMessage(ctx, msg); err != nil {
		t.Fatal(err)
	}
	sess, err := st.Session(ctx, tgID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := sess.State, stateRegLast; got != want {
		t.Fatalf("typed cancel word must be saved as the first name, State = %v, want %v", got, want)
	}
	if got, want := sess.Data["first_name"], cancelWord; got != want {
		t.Fatalf("typed cancel word must be saved as the first name, first_name = %q, want %q", got, want)
	}
	if got, want := tg.textsTo("202"), b.tx("reg.ask_last"); !strings.Contains(got, want) {
		t.Fatalf("bot must ask for the last name after the cancel word, texts = %q, want to contain %q", got, want)
	}
}

func TestCancelCommandClearsStepSession(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	api, tg := newFakeTelegram(t)
	b := New(api, st, config.Config{Location: time.UTC, AdminIDs: []int64{900}})
	clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	_, invite := openExchangeForRegistration(t, b, st, ctx)
	const tgID = 203
	if err := b.handleMessage(ctx, startMessage(tgID, invite)); err != nil {
		t.Fatal(err)
	}

	msg := &tgbotapi.Message{
		From:     &tgbotapi.User{ID: tgID},
		Text:     "/cancel",
		Entities: []tgbotapi.MessageEntity{{Type: "bot_command", Offset: 0, Length: 7}},
	}
	if err := b.handleMessage(ctx, msg); err != nil {
		t.Fatal(err)
	}
	sess, err := st.Session(ctx, tgID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := sess.State, ""; got != want {
		t.Fatalf("/cancel must clear the step session, State = %q, want %q", got, want)
	}
	if got, want := tg.textsTo("203"), b.tx("common.cancelled"); !strings.Contains(got, want) {
		t.Fatalf("/cancel must answer with the cancelled text, texts = %q, want to contain %q", got, want)
	}
}

func TestStepKeyboardsHaveNoCancelButton(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	api, tg := newFakeTelegram(t)
	b := New(api, st, config.Config{Location: time.UTC, AdminIDs: []int64{900}})
	clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	_, invite := openExchangeForRegistration(t, b, st, ctx)
	const tgID = 204
	if err := b.handleMessage(ctx, startMessage(tgID, invite)); err != nil {
		t.Fatal(err)
	}
	completeRegistration(t, b, ctx, tgID)

	markups := tg.markupsTo("204")
	if got, want := len(markups), 7; got != want {
		t.Fatalf("registration must send 7 messages, len(markups) = %d, want %d", got, want)
	}
	if got, want := markups[0], ""; got != want {
		t.Fatalf("reg.intro must have no markup, markups[0] = %q, want %q", got, want)
	}
	if got, want := markups[1], `{"remove_keyboard":true,"selective":true}`; got != want {
		t.Fatalf("reg.ask_first must remove the stale keyboard, markups[1] = %q, want %q", got, want)
	}
	if got, want := markups[2], ""; got != want {
		t.Fatalf("reg.ask_last must have no markup, markups[2] = %q, want %q", got, want)
	}
	var phoneKb tgbotapi.ReplyKeyboardMarkup
	if err := json.Unmarshal([]byte(markups[3]), &phoneKb); err != nil {
		t.Fatalf("reg.ask_phone must send a reply keyboard: %v", err)
	}
	if got, want := len(phoneKb.Keyboard), 1; got != want {
		t.Fatalf("reg.ask_phone must have exactly 1 keyboard row, got %d, want %d", got, want)
	}
	if got, want := phoneKb.Keyboard[0][0].Text, b.label("btn.share_phone"); got != want {
		t.Fatalf("reg.ask_phone must only offer the contact button, Text = %q, want %q", got, want)
	}
	if got, want := phoneKb.Keyboard[0][0].RequestContact, true; got != want {
		t.Fatalf("the share-phone button must request contact, RequestContact = %v, want %v", got, want)
	}
	if got, want := markups[4], `{"remove_keyboard":true,"selective":true}`; got != want {
		t.Fatalf("reg.ask_pvz must remove the keyboard, markups[4] = %q, want %q", got, want)
	}
	var selfKb tgbotapi.ReplyKeyboardMarkup
	if err := json.Unmarshal([]byte(markups[6]), &selfKb); err != nil {
		t.Fatalf("reg.ask_self must send a reply keyboard: %v", err)
	}
	if got, want := len(selfKb.Keyboard), 1; got != want {
		t.Fatalf("reg.ask_self must have exactly 1 keyboard row, got %d, want %d", got, want)
	}
	if got, want := []string{selfKb.Keyboard[0][0].Text, selfKb.Keyboard[0][1].Text},
		[]string{b.label("btn.self_yes"), b.label("btn.self_no")}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reg.ask_self must only offer yes/no buttons, got %v, want %v", got, want)
	}

	user, err := st.UserByTG(ctx, tgID)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.startChild(ctx, user); err != nil {
		t.Fatal(err)
	}
	markups = tg.markupsTo("204")
	if got, want := len(markups), 8; got != want {
		t.Fatalf("children.ask_first must append one more message, len(markups) = %d, want %d", got, want)
	}
	if got, want := markups[7], `{"remove_keyboard":true,"selective":true}`; got != want {
		t.Fatalf("children.ask_first must remove the stale keyboard, markups[7] = %q, want %q", got, want)
	}
}
