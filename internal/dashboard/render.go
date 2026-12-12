package dashboard

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/ui"
)

// WriteJSON writes the machine-readable dashboard representation.
func WriteJSON(writer io.Writer, overview Overview) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(overview)
}

// WriteText writes the complete human-readable overview without colors.
func WriteText(writer io.Writer, overview Overview) {
	WriteTextLocalized(writer, overview, false, i18n.New(i18n.Default))
}

// WriteTextColored writes the complete human-readable overview.
func WriteTextColored(writer io.Writer, overview Overview, color bool) {
	WriteTextLocalized(writer, overview, color, i18n.New(i18n.Default))
}

// WriteTextLocalized writes the complete human-readable overview in the selected language.
func WriteTextLocalized(writer io.Writer, overview Overview, color bool, tr *i18n.Translator) {
	p := ui.New(writer, color)
	p.Heading(tr.T("dashboard.title"))
	fmt.Fprintf(p.Out, "%s\n", p.Muted(tr.T("dashboard.generated", formatTimestamp(overview.GeneratedAt))))
	writeState(p, overview, tr)
	writeLastRun(p, overview, tr)
	p.Section(tr.T("dashboard.uploads"))
	writeArtifactTable(p, overview, tr)
	p.Section(tr.T("dashboard.recent"))
	writeHistoryLocalized(p, overview, tr)
	p.Section(tr.T("dashboard.retries"))
	writeRetriesLocalized(p, overview, tr)
	p.Section(tr.T("dashboard.watcher"))
	writeWatcher(p, overview, tr)
	if len(overview.Warnings) > 0 {
		p.Section(tr.T("dashboard.hints"))
		for _, warning := range overview.Warnings {
			p.Bullet(warning)
		}
	}
}

func writeState(p *ui.Printer, overview Overview, tr *i18n.Translator) {
	if !overview.StateConfigured {
		p.Warning(tr.T("dashboard.no_state"))
		return
	}
	var line string
	if overview.LastActivity != nil {
		line = tr.T("dashboard.state_line", overview.TotalReleases, formatTimestamp(*overview.LastActivity), relative(overview.GeneratedAt, *overview.LastActivity))
	} else {
		line = tr.T("dashboard.state_no_activity", overview.TotalReleases)
	}
	fmt.Fprintf(p.Out, "  %s %s\n", tr.T("dashboard.state"), line)
}

func writeLastRun(p *ui.Printer, overview Overview, tr *i18n.Translator) {
	run := overview.LastRun
	if run == nil {
		if overview.StatusConfigured {
			p.Warning(tr.T("dashboard.last_run_missing"))
		} else {
			fmt.Fprintln(p.Out, p.Muted(tr.T("dashboard.last_run_unset")))
		}
		return
	}
	dryRun := ""
	if run.DryRun {
		dryRun = tr.T("dashboard.dryrun_suffix")
	}
	p.Label(tr.T("dashboard.last_run"), tr.T("dashboard.last_run_value",
		formatTimestamp(run.GeneratedAt), run.Mode, localizedStatus(tr, run.Result), dryRun))
	p.Label(tr.T("dashboard.found"), tr.T("dashboard.found_value", run.FoundNFOs, run.ValidReleases))
	p.Label(tr.T("dashboard.result"), tr.T("dashboard.result_counts",
		run.Uploaded, run.Duplicates, run.Rejected, run.Skipped, run.Failed, run.PendingRetries))
	if run.SkippedNFOs > 0 {
		p.Bullet(tr.T("dashboard.skipped_nfos", run.SkippedNFOs))
	}
}

func writeArtifactTable(p *ui.Printer, overview Overview, tr *i18n.Translator) {
	if !overview.StateConfigured {
		p.Muted(tr.T("dashboard.no_state_data"))
		return
	}
	headers := []string{
		tr.T("dashboard.table.artifact"),
		tr.T("dashboard.table.uploaded"),
		tr.T("dashboard.table.duplicates"),
		tr.T("dashboard.table.rejected"),
		tr.T("dashboard.table.failed"),
		tr.T("dashboard.table.attempts"),
		tr.T("dashboard.table.skipped"),
		tr.T("dashboard.table.next_retry"),
	}
	rows := make([][]string, 0, len(overview.Artifacts)+1)
	for _, artifact := range overview.Artifacts {
		rows = append(rows, []string{
			artifact.Name,
			fmt.Sprintf("%d", artifact.Uploaded),
			fmt.Sprintf("%d", artifact.Duplicates),
			fmt.Sprintf("%d", artifact.Rejected),
			fmt.Sprintf("%d", artifact.Failed),
			fmt.Sprintf("%d", artifact.Attempts),
			skippedCell(artifact.Skipped, tr),
			retryCell(artifact.NextRetry),
		})
	}
	rows = append(rows, []string{
		tr.T("dashboard.totals"),
		fmt.Sprintf("%d", overview.Totals.Uploaded),
		fmt.Sprintf("%d", overview.Totals.Duplicates),
		fmt.Sprintf("%d", overview.Totals.Rejected),
		fmt.Sprintf("%d", overview.Totals.Failed),
		fmt.Sprintf("%d", overview.Totals.Attempts),
		skippedCell(overview.Totals.Skipped, tr),
		retryCell(overview.Totals.NextRetry),
	})
	p.Table(headers, rows, []bool{false, true, true, true, true, true, true, false})
	p.Muted(tr.T("dashboard.skipped_note"))
	p.Muted(tr.T("dashboard.failed_note"))
}

// WriteHistory writes the recently processed releases.
func WriteHistory(writer io.Writer, overview Overview) {
	WriteHistoryLocalized(writer, overview, i18n.New(i18n.Default))
}

func WriteHistoryLocalized(writer io.Writer, overview Overview, tr *i18n.Translator) {
	writeHistoryLocalized(ui.New(writer, false), overview, tr)
}

func writeHistoryLocalized(p *ui.Printer, overview Overview, tr *i18n.Translator) {
	if len(overview.Recent) == 0 {
		fmt.Fprintln(p.Out, p.Muted(tr.T("dashboard.no_entries")))
		return
	}
	rows := make([][]string, 0, len(overview.Recent))
	for _, release := range overview.Recent {
		statuses := make([]string, 0, len(release.Artifacts))
		for _, artifact := range release.Artifacts {
			status := statusLabel(tr, artifact.Result)
			if artifact.Result == "retry" && artifact.Attempts > 0 {
				status = fmt.Sprintf("%s(%d)", status, artifact.Attempts)
			}
			statuses = append(statuses, artifact.Name+"="+status)
		}
		status := strings.Join(statuses, " ")
		if status == "" {
			status = tr.T("status.offen")
		}
		rows = append(rows, []string{clip(release.Name, 48), formatTimestamp(release.LastActivity), status})
	}
	p.Table([]string{tr.T("dashboard.history.release"), tr.T("dashboard.history.last"), tr.T("dashboard.history.status")}, rows, []bool{false, false, false})
}

// WriteRetries writes the open retries and their next attempt time.
func WriteRetries(writer io.Writer, overview Overview) {
	WriteRetriesLocalized(writer, overview, i18n.New(i18n.Default))
}

func WriteRetriesLocalized(writer io.Writer, overview Overview, tr *i18n.Translator) {
	writeRetriesLocalized(ui.New(writer, false), overview, tr)
}

func writeRetriesLocalized(p *ui.Printer, overview Overview, tr *i18n.Translator) {
	line := tr.T("dashboard.open_retry", overview.OpenRetryCount)
	if overview.NextRetry != nil {
		line += " · " + tr.T("dashboard.next_retry", formatTimestamp(*overview.NextRetry), relative(overview.GeneratedAt, *overview.NextRetry))
	}
	if overview.OpenRetryCount > len(overview.OpenRetries) {
		line += " · " + tr.T("dashboard.showing_retries", len(overview.OpenRetries), overview.OpenRetryCount)
	}
	if overview.OpenRetryCount == 0 {
		p.Success(line)
		return
	}
	p.Warning(line)
	for _, retry := range overview.OpenRetries {
		fmt.Fprintf(p.Out, "  %s %s\n", p.Red("!"), tr.T("dashboard.retry_detail",
			retry.Release, retry.Artifact, retry.Attempts,
			formatTimestamp(retry.NextAttempt), relative(overview.GeneratedAt, retry.NextAttempt)))
		if retry.LastError != "" {
			fmt.Fprintf(p.Out, "    %s\n", p.Muted(tr.T("dashboard.retry_error", retry.LastError)))
		}
	}
}

func writeWatcher(p *ui.Printer, overview Overview, tr *i18n.Translator) {
	watcher := overview.Watcher
	if watcher == nil {
		if overview.StateConfigured {
			fmt.Fprintln(p.Out, p.Muted(tr.T("dashboard.watcher_none")))
		} else {
			fmt.Fprintln(p.Out, p.Muted(tr.T("dashboard.watcher_unavailable")))
		}
		return
	}
	if watcher.Active {
		p.Label(tr.T("dashboard.watcher.status"), p.Green(tr.T("dashboard.watcher.active")))
	} else {
		p.Label(tr.T("dashboard.watcher.status"), p.Yellow(tr.T("dashboard.watcher.stale")))
	}
	p.Label(tr.T("dashboard.watcher.pid"), fmt.Sprintf("%d", watcher.PID))
	p.Label(tr.T("dashboard.watcher.started"), formatTimestamp(watcher.StartedAt))
	p.Label(tr.T("dashboard.watcher.heartbeat"), fmt.Sprintf("%s (%s)", formatTimestamp(watcher.Heartbeat), relative(overview.GeneratedAt, watcher.Heartbeat)))
}

func skippedCell(value *int, tr *i18n.Translator) string {
	if value == nil {
		return tr.T("dashboard.na")
	}
	return fmt.Sprintf("%d", *value)
}

func retryCell(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.Local().Format("2006-01-02 15:04")
}

func localizedStatus(tr *i18n.Translator, result string) string {
	if key := "status." + result; i18n.Has(key) {
		return tr.T(key)
	}
	return result
}

func statusLabel(tr *i18n.Translator, result string) string {
	switch result {
	case "uploaded":
		return tr.T("status.uploaded")
	case "duplicate":
		return tr.T("status.duplicate")
	case "rejected":
		return tr.T("status.rejected")
	case "retry":
		return tr.T("status.retry")
	case "skipped":
		return tr.T("status.skipped")
	case "planned":
		return tr.T("status.planned")
	case "failed":
		return tr.T("status.failed")
	default:
		return result
	}
}

func formatTimestamp(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.Local().Format("2006-01-02 15:04:05")
}

func relative(now, value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	delta := value.Sub(now)
	if delta < 0 {
		return "vor " + humanDuration(-delta)
	}
	return "in " + humanDuration(delta)
}

func humanDuration(duration time.Duration) string {
	switch {
	case duration < time.Minute:
		seconds := int(duration.Seconds())
		if seconds < 1 {
			seconds = 1
		}
		return fmt.Sprintf("%ds", seconds)
	case duration < time.Hour:
		return fmt.Sprintf("%dm", int(duration.Minutes()))
	case duration < 48*time.Hour:
		return fmt.Sprintf("%dh", int(duration.Hours()))
	default:
		return fmt.Sprintf("%dd", int(duration.Hours()/24))
	}
}

func clip(value string, width int) string {
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}
