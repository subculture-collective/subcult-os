package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// The categories are a fixed list, so a published summary cannot carry a name.
// Totals appear in this order.
var (
	moneyInCategories  = []string{"tickets", "door", "bar", "merch", "donations", "other_income"}
	moneyOutCategories = []string{"performers", "venue", "crew", "equipment", "promotion", "fees", "donated", "other_costs"}
	moneyRemainders    = []string{"next_show", "organizers", "unspecified"}
)

// moneySummaryEntryDTO is one private amount behind the summary: the ticket
// sales, a settlement adjustment or a recorded payment.
type moneySummaryEntryDTO struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Direction   string `json:"direction" enum:"income,expense"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Category    string `json:"category" enum:"tickets,door,bar,merch,donations,other_income,performers,venue,crew,equipment,promotion,fees,donated,other_costs"`
}

type moneyAmountDTO struct {
	Currency    string `json:"currency"`
	AmountCents int64  `json:"amountCents"`
}

type moneySummaryDraftDTO struct {
	Entries []moneySummaryEntryDTO `json:"entries"`
	// Unpaid is what recorded bills still leave to pay. The summary omits it.
	Unpaid    []moneyAmountDTO `json:"unpaid"`
	Remainder string           `json:"remainder" enum:"next_show,organizers,unspecified"`
	// Revision names these amounts. Publishing refuses any other.
	Revision              string                 `json:"revision"`
	SettlementFinalizedAt *string                `json:"settlementFinalizedAt"`
	Published             *publicMoneySummaryDTO `json:"published"`
}

type publicMoneyCategoryDTO struct {
	Category    string `json:"category" enum:"tickets,door,bar,merch,donations,other_income,performers,venue,crew,equipment,promotion,fees,donated,other_costs"`
	AmountCents int64  `json:"amountCents"`
}

type publicMoneyCurrencyDTO struct {
	Currency       string                   `json:"currency"`
	In             []publicMoneyCategoryDTO `json:"in"`
	Out            []publicMoneyCategoryDTO `json:"out"`
	InCents        int64                    `json:"inCents"`
	OutCents       int64                    `json:"outCents"`
	RemainderCents int64                    `json:"remainderCents"`
}

type publicMoneySummaryDTO struct {
	Currencies  []publicMoneyCurrencyDTO `json:"currencies"`
	Remainder   string                   `json:"remainder" enum:"next_show,organizers,unspecified"`
	PublishedAt string                   `json:"publishedAt"`
	// OutOfDate is true when the organizer's figures changed after publishing.
	OutOfDate bool `json:"outOfDate"`
}

// publicClosedShowDTO is all the public sees of a show that has closed, and only
// while its money summary is published.
type publicClosedShowDTO struct {
	Title        string                `json:"title"`
	StartsAt     string                `json:"startsAt"`
	TimeZone     *string               `json:"timeZone"`
	PublicSlug   string                `json:"publicSlug"`
	MoneySummary publicMoneySummaryDTO `json:"moneySummary"`
}

type moneySummaryRequest struct {
	Revision   string            `json:"revision"`
	Categories map[string]string `json:"categories"`
	Remainder  string            `json:"remainder"`
}

// moneySummaryEntries lists the money that moved: ticket sales less refunds,
// adjustments and the current recorded payments. Budgets and bills are plans, so they are left
// out. An entry keeps its key when a payment is corrected.
func moneySummaryEntries(snapshot eventSettlementExportSnapshot) []moneySummaryEntryDTO {
	entries := []moneySummaryEntryDTO{}
	add := func(key, label, direction string, amountCents int64, currency, category string) {
		if amountCents < 0 {
			amountCents, direction, category = -amountCents, "expense", "other_costs"
		}
		if amountCents != 0 {
			entries = append(entries, moneySummaryEntryDTO{Key: key, Label: label, Direction: direction, AmountCents: amountCents, Currency: currency, Category: category})
		}
	}
	tickets := "Paid tickets"
	if snapshot.RefundedCents > 0 {
		tickets = "Paid tickets, less refunds"
	}
	add("tickets", tickets, "income", int64(snapshot.GrossPaidRevenueCents)-snapshot.RefundedCents, snapshot.Currency, "tickets")
	for _, adjustment := range snapshot.Adjustments {
		add("adjustment:"+adjustment.ID, adjustment.Label, "income", int64(adjustment.AmountCents), snapshot.Currency, "other_income")
	}
	roots := financeLineRoots(snapshot.FinanceLines)
	for _, line := range snapshot.FinanceLines {
		if !line.IsCurrent || line.EntryType != "actual_payment" {
			continue
		}
		category := "other_income"
		if line.Direction == "expense" {
			category = "other_costs"
		}
		add("payment:"+roots[line.ID], line.Label, line.Direction, line.AmountCents, line.Currency, category)
	}
	return entries
}

// financeLineRoots maps each line to the original it corrects, or to itself.
// Lines are in the order they were recorded, so an original comes first.
func financeLineRoots(lines []eventFinanceExportRow) map[string]string {
	roots := make(map[string]string, len(lines))
	for _, line := range lines {
		root := line.ID
		if line.CorrectsLineID != nil {
			if original, ok := roots[*line.CorrectsLineID]; ok {
				root = original
			}
		}
		roots[line.ID] = root
	}
	return roots
}

// unpaidBills adds up what recorded payments have not yet covered.
func unpaidBills(lines []eventFinanceExportRow) []moneyAmountDTO {
	roots := financeLineRoots(lines)
	paid := map[string]int64{}
	for _, line := range lines {
		if line.IsCurrent && line.EntryType == "actual_payment" && line.PayableLineID != nil {
			paid[*line.PayableLineID] += line.AmountCents
		}
	}
	unpaid := []moneyAmountDTO{}
	for _, line := range lines {
		if !line.IsCurrent || line.EntryType != "payable" {
			continue
		}
		left := line.AmountCents - paid[roots[line.ID]]
		if left <= 0 {
			continue
		}
		index := slices.IndexFunc(unpaid, func(amount moneyAmountDTO) bool { return amount.Currency == line.Currency })
		if index < 0 {
			index = len(unpaid)
			unpaid = append(unpaid, moneyAmountDTO{Currency: line.Currency})
		}
		unpaid[index].AmountCents += left
	}
	return unpaid
}

// moneySummaryRevision changes when an amount does. Labels and categories do
// not change it.
func moneySummaryRevision(settlementID string, entries []moneySummaryEntryDTO) string {
	type amount struct {
		Key, Direction, Currency string
		AmountCents              int64
	}
	amounts := make([]amount, 0, len(entries))
	for _, entry := range entries {
		amounts = append(amounts, amount{entry.Key, entry.Direction, entry.Currency, entry.AmountCents})
	}
	encoded, _ := json.Marshal([]any{settlementID, amounts})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// chooseMoneyCategories puts the organizer's choices on the entries. A choice
// for an amount that no longer exists is ignored.
func chooseMoneyCategories(entries []moneySummaryEntryDTO, categories map[string]string) error {
	for index, entry := range entries {
		category, chosen := categories[entry.Key]
		if !chosen {
			continue
		}
		allowed := moneyInCategories
		if entry.Direction == "expense" {
			allowed = moneyOutCategories
		}
		if !slices.Contains(allowed, category) {
			return refuse(http.StatusBadRequest, "choose a listed category for each amount")
		}
		entries[index].Category = category
	}
	return nil
}

func totalMoneySummary(entries []moneySummaryEntryDTO) []publicMoneyCurrencyDTO {
	currencies := []publicMoneyCurrencyDTO{}
	for _, entry := range entries {
		index := slices.IndexFunc(currencies, func(total publicMoneyCurrencyDTO) bool { return total.Currency == entry.Currency })
		if index < 0 {
			index = len(currencies)
			currencies = append(currencies, publicMoneyCurrencyDTO{Currency: entry.Currency, In: []publicMoneyCategoryDTO{}, Out: []publicMoneyCategoryDTO{}})
		}
		total := &currencies[index]
		if entry.Direction == "income" {
			total.In = addMoneyCategory(total.In, moneyInCategories, entry)
			total.InCents += entry.AmountCents
		} else {
			total.Out = addMoneyCategory(total.Out, moneyOutCategories, entry)
			total.OutCents += entry.AmountCents
		}
		total.RemainderCents = total.InCents - total.OutCents
	}
	return currencies
}

func addMoneyCategory(totals []publicMoneyCategoryDTO, order []string, entry moneySummaryEntryDTO) []publicMoneyCategoryDTO {
	index, found := slices.BinarySearchFunc(totals, entry.Category, func(total publicMoneyCategoryDTO, category string) int {
		return slices.Index(order, total.Category) - slices.Index(order, category)
	})
	if !found {
		totals = slices.Insert(totals, index, publicMoneyCategoryDTO{Category: entry.Category})
	}
	totals[index].AmountCents += entry.AmountCents
	return totals
}

// moneySummarySource is a finalized settlement with the amounts behind it.
type moneySummarySource struct {
	snapshot eventSettlementExportSnapshot
	entries  []moneySummaryEntryDTO
	revision string
}

func newMoneySummarySource(snapshot eventSettlementExportSnapshot) moneySummarySource {
	entries := moneySummaryEntries(snapshot)
	return moneySummarySource{snapshot, entries, moneySummaryRevision(snapshot.SettlementID, entries)}
}

func loadMoneySummarySource(ctx context.Context, tx pgx.Tx, eventID string) (moneySummarySource, error) {
	snapshot, err := readEventSettlementExport(ctx, tx, eventID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return moneySummarySource{}, err
	}
	if err != nil || snapshot.Status != "finalized" {
		return moneySummarySource{}, refuse(http.StatusConflict, "finalize the settlement before publishing a money summary")
	}
	return newMoneySummarySource(snapshot), nil
}

// summarize applies the organizer's choices and adds up what the public will see.
func (s moneySummarySource) summarize(req moneySummaryRequest) (publicMoneySummaryDTO, error) {
	if req.Revision != s.revision {
		return publicMoneySummaryDTO{}, refuse(http.StatusConflict, "the figures changed; check them again before publishing")
	}
	if !slices.Contains(moneyRemainders, req.Remainder) {
		return publicMoneySummaryDTO{}, refuse(http.StatusBadRequest, "choose where the remainder went")
	}
	if len(s.entries) == 0 {
		return publicMoneySummaryDTO{}, refuse(http.StatusConflict, "there are no amounts to publish")
	}
	if err := chooseMoneyCategories(s.entries, req.Categories); err != nil {
		return publicMoneySummaryDTO{}, err
	}
	return publicMoneySummaryDTO{
		Currencies: totalMoneySummary(s.entries), Remainder: req.Remainder,
		PublishedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

// moneySummaryCommand runs one read or change of an event's summary by an owner
// or finance member. The event's lock keeps payments from being recorded
// meanwhile.
func (a *App) moneySummaryCommand(w http.ResponseWriter, r *http.Request, fallback string, work func(tx pgx.Tx, event *lockedEvent, actorID string) error) bool {
	w.Header().Set("Cache-Control", "no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return false
	}
	var event *lockedEvent
	err := a.runOperatorCommand(r, permFinance, func(tx pgx.Tx) (workspaceID string, err error) {
		if event, err = a.lockEvent(r.Context(), tx, r.PathValue("eventID")); err != nil {
			return "", err
		}
		return event.WorkspaceID, nil
	}, func(tx pgx.Tx, actorID string) error {
		return work(tx, event, actorID)
	})
	if err != nil {
		writeCommandError(w, err, fallback)
		return false
	}
	return true
}

func (a *App) handleGetMoneySummary(w http.ResponseWriter, r *http.Request) {
	var draft moneySummaryDraftDTO
	if a.moneySummaryCommand(w, r, "could not load the money summary", func(tx pgx.Tx, event *lockedEvent, _ string) error {
		source, err := loadMoneySummarySource(r.Context(), tx, event.ID)
		if err != nil {
			return err
		}
		draft, err = loadMoneySummaryDraft(r.Context(), tx, event.ID, source)
		return err
	}) {
		writeJSON(w, http.StatusOK, draft)
	}
}

func (a *App) handlePreviewMoneySummary(w http.ResponseWriter, r *http.Request) {
	var req moneySummaryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var summary publicMoneySummaryDTO
	if a.moneySummaryCommand(w, r, "could not preview the money summary", func(tx pgx.Tx, event *lockedEvent, _ string) error {
		source, err := loadMoneySummarySource(r.Context(), tx, event.ID)
		if err != nil {
			return err
		}
		summary, err = source.summarize(req)
		return err
	}) {
		writeJSON(w, http.StatusOK, summary)
	}
}

func (a *App) handlePublishMoneySummary(w http.ResponseWriter, r *http.Request) {
	var req moneySummaryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var draft moneySummaryDraftDTO
	if a.moneySummaryCommand(w, r, "could not publish the money summary", func(tx pgx.Tx, event *lockedEvent, actorID string) error {
		if event.CancelledAt.Valid {
			// Its guests are still getting their money back, so the figures would not hold.
			return refuse(http.StatusConflict, "This show was cancelled, so it has no public money summary.")
		}
		ctx := r.Context()
		source, err := loadMoneySummarySource(ctx, tx, event.ID)
		if err != nil {
			return err
		}
		summary, err := source.summarize(req)
		if err != nil {
			return err
		}
		categories := make(map[string]string, len(source.entries))
		for _, entry := range source.entries {
			categories[entry.Key] = entry.Category
		}
		if _, err := tx.Exec(ctx, `
			insert into event_money_summaries (event_id, revision, categories, remainder, summary, published_at, published_by_person_id)
			values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (event_id) do update set revision = excluded.revision, categories = excluded.categories,
			  remainder = excluded.remainder, summary = excluded.summary, published_at = excluded.published_at,
			  published_by_person_id = excluded.published_by_person_id
		`, event.ID, source.revision, categories, req.Remainder, summary, summary.PublishedAt, actorID); err != nil {
			return err
		}
		if err := auditTx(ctx, tx, actorID, "event.money_summary_published", "event", event.ID, map[string]any{
			"settlementId": source.snapshot.SettlementID, "revision": source.revision, "summary": summary,
		}); err != nil {
			return err
		}
		draft, err = loadMoneySummaryDraft(ctx, tx, event.ID, source)
		return err
	}) {
		writeJSON(w, http.StatusOK, draft)
	}
}

func (a *App) handleWithdrawMoneySummary(w http.ResponseWriter, r *http.Request) {
	if a.moneySummaryCommand(w, r, "could not withdraw the money summary", func(tx pgx.Tx, event *lockedEvent, actorID string) error {
		tag, err := tx.Exec(r.Context(), `delete from event_money_summaries where event_id = $1`, event.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return auditTx(r.Context(), tx, actorID, "event.money_summary_withdrawn", "event", event.ID, nil)
	}) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// loadMoneySummaryDraft returns the current amounts with the categories last
// published for them, and the published summary if there is one.
func loadMoneySummaryDraft(ctx context.Context, tx pgx.Tx, eventID string, source moneySummarySource) (moneySummaryDraftDTO, error) {
	draft := moneySummaryDraftDTO{
		Entries: source.entries, Unpaid: unpaidBills(source.snapshot.FinanceLines), Remainder: "unspecified",
		Revision: source.revision, SettlementFinalizedAt: nullableTimeString(source.snapshot.FinalizedAt),
	}
	var categories map[string]string
	var revision string
	var summary publicMoneySummaryDTO
	err := tx.QueryRow(ctx, `select revision, categories, remainder, summary from event_money_summaries where event_id = $1`, eventID).
		Scan(&revision, &categories, &draft.Remainder, &summary)
	if errors.Is(err, pgx.ErrNoRows) {
		return draft, nil
	}
	if err != nil {
		return draft, err
	}
	summary.OutOfDate = revision != source.revision
	draft.Published = &summary
	return draft, chooseMoneyCategories(draft.Entries, categories)
}

// handlePublicMoneySummary answers only for a closed show whose summary is
// published. Every other closed show stays hidden, as before.
func (a *App) handlePublicMoneySummary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var show publicClosedShowDTO
	var eventID, revision string
	var startsAt time.Time
	err := a.db.QueryRow(r.Context(), `
		select e.id, e.title, e.starts_at, e.time_zone, coalesce(e.public_slug, e.id::text), m.revision, m.summary
		from events e join event_money_summaries m on m.event_id = e.id
		where `+publicEventMatch+` and e.status = 'end_of_night'
	`, r.PathValue("slug")).Scan(&eventID, &show.Title, &startsAt, &show.TimeZone, &show.PublicSlug, &revision, &show.MoneySummary)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "money summary not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load money summary")
		return
	}
	snapshot, err := a.loadEventSettlementExport(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load money summary")
		return
	}
	show.StartsAt = startsAt.UTC().Format(time.RFC3339Nano)
	show.MoneySummary.OutOfDate = newMoneySummarySource(snapshot).revision != revision
	writeJSON(w, http.StatusOK, show)
}
