// Package cli renders SDK results as pretty terminal output or JSON.
// Rendering only — no business logic lives here.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

// Options selects the output mode.
type Options struct {
	JSON    bool
	Verbose bool
}

// errlessWriter drops write errors: terminal rendering is best-effort, and
// a closed pipe must not crash the report. Callers who care about write
// errors (JSON output) use the writer directly.
type errlessWriter struct{ w io.Writer }

func (e errlessWriter) Write(p []byte) (int, error) {
	n, _ := e.w.Write(p)
	return n, nil
}

// Render writes v to w. JSON mode emits the struct verbatim (indented);
// pretty mode renders known types, falling back to JSON for strangers.
func Render(w io.Writer, v any, o Options) error {
	if o.JSON {
		return writeJSON(w, v)
	}
	switch t := v.(type) {
	case domain.QueryResult:
		return renderQuery(errlessWriter{w}, t, o)
	case registrar.PurchaseResult:
		return renderPurchase(errlessWriter{w}, t)
	default:
		return writeJSON(w, v)
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// styles builds lipgloss styles bound to w: non-TTY writers get the Ascii
// profile, so no ANSI codes ever leak into pipes or captured output.
func styles(w io.Writer) (header, dim, good, warn, bad lipgloss.Style) {
	r := lipgloss.NewRenderer(w)
	header = r.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	dim = r.NewStyle().Foreground(lipgloss.Color("241"))
	good = r.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	warn = r.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	bad = r.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	return header, dim, good, warn, bad
}

func renderQuery(w errlessWriter, q domain.QueryResult, o Options) error {
	header, dim, good, warn, bad := styles(w)
	fmt.Fprintf(w, "%s %s\n", header.Render("◆ "+q.Domain), dim.Render(q.Parts.ETLDPlus1+" · tld "+q.Parts.TLD))
	fmt.Fprintf(w, "%s %s\n", header.Render("verdict "), verdictStyle(good, warn, dim, header, q.Verdict).Render(string(q.Verdict)))
	for _, r := range q.Reasons {
		fmt.Fprintf(w, "  %s\n", dim.Render("· "+r))
	}
	fmt.Fprintln(w)
	writeDNS(w, q.DNS, header, dim)
	fmt.Fprintln(w)
	writeWhois(w, q.Whois, header, dim)
	if q.Purchasability != nil {
		fmt.Fprintln(w)
		writePurchasing(w, q.Purchasability, header, dim, good, warn, bad)
	}
	if q.RegistrarNote != "" {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%s %s\n", header.Render("registrar"), dim.Render(q.RegistrarNote))
	}
	for _, e := range q.Errors {
		fmt.Fprintf(w, "%s %s\n", bad.Render("error"), e)
	}
	if o.Verbose && q.Whois.Raw != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, dim.Render("─── raw whois ───"))
		fmt.Fprintln(w, q.Whois.Raw)
	}
	return nil
}

func verdictStyle(good, warn, dim, header lipgloss.Style, v domain.Verdict) lipgloss.Style {
	switch v {
	case domain.VerdictAvailable:
		return good
	case domain.VerdictRegistered:
		return header
	case domain.VerdictReserved, domain.VerdictPremium:
		return warn
	default:
		return dim
	}
}

func writeDNS(w errlessWriter, d dns.Result, header, dim lipgloss.Style) {
	fmt.Fprintln(w, header.Render("▸ DNS"))
	if len(d.NS)+len(d.MX)+len(d.A) == 0 {
		fmt.Fprintln(w, "  "+dim.Render("no records"))
		return
	}
	for _, ns := range d.NS {
		fmt.Fprintf(w, "  NS   %s\n", ns.Host)
	}
	for _, mx := range d.MX {
		fmt.Fprintf(w, "  MX   %d %s\n", mx.Priority, mx.Host)
	}
	for _, a := range d.A {
		fmt.Fprintf(w, "  A    %s\n", a.IP)
	}
}

func writeWhois(w errlessWriter, s whois.Result, header, dim lipgloss.Style) {
	fmt.Fprintln(w, header.Render("▸ WHOIS"))
	if s.Registrar == "" && s.Created == "" && s.Expires == "" && len(s.NameServers) == 0 {
		fmt.Fprintln(w, "  "+dim.Render("no record data"))
		return
	}
	fmt.Fprintf(w, "  registrar  %s\n", s.Registrar)
	if s.Created != "" {
		fmt.Fprintf(w, "  created    %s\n", s.Created)
	}
	if s.Expires != "" {
		fmt.Fprintf(w, "  expires    %s\n", s.Expires)
	}
	if len(s.Statuses) > 0 {
		fmt.Fprintf(w, "  status     %s\n", strings.Join(s.Statuses, ", "))
	}
	if len(s.NameServers) > 0 {
		fmt.Fprintf(w, "  nameserver %s\n", strings.Join(s.NameServers, ", "))
	}
}

func writePurchasing(w errlessWriter, av *registrar.Availability, header, dim, good, warn, bad lipgloss.Style) {
	fmt.Fprintf(w, "%s %s\n", header.Render("▸ registrar"), dim.Render(av.Domain))
	switch {
	case av.Reserved:
		fmt.Fprintf(w, "  %s reserved — advanced purchase only\n", warn.Render("✗"))
	case !av.Purchasable:
		fmt.Fprintf(w, "  %s not purchasable: %s\n", bad.Render("✗"), av.Message)
	case av.Premium:
		fmt.Fprintf(w, "  %s premium — %s\n", warn.Render("◆"), priceString(av.Price))
	default:
		fmt.Fprintf(w, "  %s purchasable — %s\n", good.Render("✔"), priceString(av.Price))
	}
}

func renderPurchase(w errlessWriter, p registrar.PurchaseResult) error {
	header, dim, good, warn, _ := styles(w)
	if p.DryRun {
		fmt.Fprintln(w, warn.Render("⚠ DRY RUN — no purchase was made"))
		fmt.Fprintf(w, "  %s %s\n", header.Render("domain   "), p.Domain)
		fmt.Fprintf(w, "  %s %s\n", header.Render("registrar"), p.Registrar)
		fmt.Fprintf(w, "  %s %s\n", header.Render("price    "), priceString(p.Price))
		fmt.Fprintf(w, "  %s %s\n", header.Render("plan     "), dim.Render(p.Message))
		return nil
	}
	fmt.Fprintln(w, good.Render("✔ purchased "+p.Domain))
	fmt.Fprintf(w, "  %s %s\n", header.Render("registrar"), p.Registrar)
	fmt.Fprintf(w, "  %s %s\n", header.Render("order    "), p.OrderID)
	fmt.Fprintf(w, "  %s %s\n", header.Render("price    "), priceString(p.Price))
	fmt.Fprintln(w, "  "+dim.Render(p.Message))
	return nil
}

func priceString(p *registrar.Price) string {
	if p == nil {
		return "price unavailable"
	}
	return fmt.Sprintf("%.2f %s", p.Amount, p.Currency)
}

// RenderBrainstorm writes the brainstorm table: one row per suggested
// domain with its verdict and registrar price. JSON callers use Render's
// JSON fallback on their own struct instead.
func RenderBrainstorm(w io.Writer, idea, model string, results []domain.QueryResult, hidden int) error {
	e := errlessWriter{w}
	header, dim, good, warn, _ := styles(w)
	fmt.Fprintf(e, "%s %s\n", header.Render("◆ domain ideas"), dim.Render("model "+model))
	fmt.Fprintf(e, "  %s\n", dim.Render("\""+truncate(idea, 70)+"\""))
	fmt.Fprintln(e)
	width := len("#")
	for _, r := range results {
		if len(r.Domain) > width {
			width = len(r.Domain)
		}
	}
	fmt.Fprintf(e, "  %-2s %-*s  %-10s  %s\n", "#", width, "domain", "verdict", "price")
	for i, r := range results {
		// pad before styling so ANSI codes never break column alignment
		verdict := verdictStyle(good, warn, dim, header, r.Verdict).Render(fmt.Sprintf("%-10s", string(r.Verdict)))
		fmt.Fprintf(e, "  %-2d %-*s  %s  %s\n", i+1, width, r.Domain, verdict, priceLabel(r))
	}
	fmt.Fprintln(e)
	if hidden > 0 {
		fmt.Fprintf(e, "  %s\n", dim.Render(fmt.Sprintf("%d suggestion(s) hidden — registered, unverifiable or invalid", hidden)))
	}
	dot := dim.Render("·")
	fmt.Fprintf(e, "  %s pick a number to buy (asks y/N first) %s r = re-roll %s anything else quits\n", dot, dot, dot)
	return nil
}

// priceLabel is the brainstorm table's price column.
func priceLabel(r domain.QueryResult) string {
	if r.Purchasability == nil {
		return "—"
	}
	if r.Purchasability.Price == nil {
		return r.Purchasability.Message
	}
	return priceString(r.Purchasability.Price)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
