package dashboard

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteJSON writes the machine-readable dashboard representation.
func WriteJSON(writer io.Writer, overview Overview) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(overview)
}

// WriteText writes the complete human-readable overview.
func WriteText(writer io.Writer, overview Overview) {
	now := overview.GeneratedAt
	fmt.Fprintf(writer, "CrowdNFO Dashboard · %s\n\n", formatTimestamp(now))
	writeState(writer, overview)
	writeLastRun(writer, overview)
	fmt.Fprintln(writer)
	writeArtifactTable(writer, overview)
	fmt.Fprintln(writer)
	WriteHistory(writer, overview)
	fmt.Fprintln(writer)
	WriteRetries(writer, overview)
	fmt.Fprintln(writer)
	writeWatcher(writer, overview)
	if len(overview.Warnings) > 0 {
		fmt.Fprintln(writer, "\nHinweise:")
		for _, warning := range overview.Warnings {
			fmt.Fprintf(writer, "  - %s\n", warning)
		}
	}
}

func writeState(writer io.Writer, overview Overview) {
	if !overview.StateConfigured {
		fmt.Fprintln(writer, "State: nicht konfiguriert; Upload-Statistiken sind nicht verfügbar.")
		return
	}
	line := fmt.Sprintf("State: %d Releases", overview.TotalReleases)
	if overview.LastActivity != nil {
		line += fmt.Sprintf(" · letzte Aktivität: %s (%s)", formatTimestamp(*overview.LastActivity), relative(overview.GeneratedAt, *overview.LastActivity))
	} else {
		line += " · keine Aktivität gespeichert"
	}
	fmt.Fprintln(writer, line)
}

func writeLastRun(writer io.Writer, overview Overview) {
	run := overview.LastRun
	if run == nil {
		if overview.StatusConfigured {
			fmt.Fprintln(writer, "Letzter Lauf: keine Daten (Statusbericht fehlt oder ist unlesbar, siehe Hinweise)")
		} else {
			fmt.Fprintln(writer, "Letzter Lauf: nicht verfügbar (status_file ist nicht konfiguriert)")
		}
		return
	}
	dryRun := ""
	if run.DryRun {
		dryRun = " · Dry-Run"
	}
	fmt.Fprintf(writer, "Letzter Lauf: %s (%s, %s%s) · gefunden %d · gültig %d · hochgeladen %d · Duplikate %d · abgelehnt %d · übersprungen %d · fehlgeschlagen %d · offene Retries %d\n",
		formatTimestamp(run.GeneratedAt), run.Mode, run.Result, dryRun,
		run.FoundNFOs, run.ValidReleases, run.Uploaded, run.Duplicates,
		run.Rejected, run.Skipped, run.Failed, run.PendingRetries)
	if run.SkippedNFOs > 0 {
		fmt.Fprintf(writer, "  Übersprungene NFO-Dateien im letzten Lauf: %d\n", run.SkippedNFOs)
	}
}

func writeArtifactTable(writer io.Writer, overview Overview) {
	fmt.Fprintln(writer, "Uploads (aktueller State pro Release und Upload-Art, keine kumulierte Historie):")
	if !overview.StateConfigured {
		fmt.Fprintln(writer, "  keine State-Daten konfiguriert")
		return
	}
	fmt.Fprintf(writer, "  %-10s %11s %10s %9s %14s %8s %13s %20s\n",
		"Art", "Hochgeladen", "Duplikate", "Abgelehnt", "Fehlgeschlagen", "Versuche", "Übersprungen*", "Nächster Retry")
	for _, artifact := range overview.Artifacts {
		fmt.Fprintf(writer, "  %-10s %11d %10d %9d %14d %8d %13s %20s\n",
			artifact.Name, artifact.Uploaded, artifact.Duplicates, artifact.Rejected,
			artifact.Failed, artifact.Attempts, skippedCell(artifact.Skipped), retryCell(artifact.NextRetry))
	}
	fmt.Fprintf(writer, "  %-10s %11d %10d %9d %14d %8d %13s %20s\n",
		overview.Totals.Name, overview.Totals.Uploaded, overview.Totals.Duplicates, overview.Totals.Rejected,
		overview.Totals.Failed, overview.Totals.Attempts, skippedCell(overview.Totals.Skipped), retryCell(overview.Totals.NextRetry))
	fmt.Fprintln(writer, "  * Übersprungen stammt aus dem letzten gespeicherten Statusbericht; der State speichert diesen Zustand nicht. k. A. = keine Daten.")
	fmt.Fprintln(writer, "  Fehlgeschlagen/Versuche zählen nur offene Wiederholungen, nicht die gesamte Historie.")
}

// WriteHistory writes the recently processed releases.
func WriteHistory(writer io.Writer, overview Overview) {
	fmt.Fprintln(writer, "Zuletzt verarbeitete Releases:")
	if len(overview.Recent) == 0 {
		fmt.Fprintln(writer, "  keine Einträge")
		return
	}
	nameWidth := len("Release")
	for _, release := range overview.Recent {
		if length := len([]rune(release.Name)); length > nameWidth {
			nameWidth = length
		}
	}
	if nameWidth > 48 {
		nameWidth = 48
	}
	fmt.Fprintf(writer, "  %-*s  %-19s  %s\n", nameWidth, "Release", "Zuletzt", "Status")
	for _, release := range overview.Recent {
		statuses := make([]string, 0, len(release.Artifacts))
		for _, artifact := range release.Artifacts {
			status := statusLabel(artifact.Result)
			if artifact.Result == "retry" && artifact.Attempts > 0 {
				status = fmt.Sprintf("%s(%d)", status, artifact.Attempts)
			}
			statuses = append(statuses, artifact.Name+"="+status)
		}
		status := strings.Join(statuses, " ")
		if status == "" {
			status = "offen"
		}
		fmt.Fprintf(writer, "  %-*s  %-19s  %s\n", nameWidth, clip(release.Name, nameWidth), formatTimestamp(release.LastActivity), status)
	}
}

// WriteRetries writes the open retries and their next attempt time.
func WriteRetries(writer io.Writer, overview Overview) {
	line := fmt.Sprintf("Offene Wiederholungen: %d", overview.OpenRetryCount)
	if overview.NextRetry != nil {
		line += fmt.Sprintf(" · nächster Versuch: %s (%s)", formatTimestamp(*overview.NextRetry), relative(overview.GeneratedAt, *overview.NextRetry))
	}
	if overview.OpenRetryCount > len(overview.OpenRetries) {
		line += fmt.Sprintf(" · zeige %d von %d", len(overview.OpenRetries), overview.OpenRetryCount)
	}
	fmt.Fprintln(writer, line)
	if len(overview.OpenRetries) == 0 {
		return
	}
	for _, retry := range overview.OpenRetries {
		fmt.Fprintf(writer, "  - %s · %s · Versuche: %d · nächster Versuch: %s (%s)\n",
			retry.Release, retry.Artifact, retry.Attempts, formatTimestamp(retry.NextAttempt), relative(overview.GeneratedAt, retry.NextAttempt))
		if retry.LastError != "" {
			fmt.Fprintf(writer, "    Fehler: %s\n", retry.LastError)
		}
	}
}

func writeWatcher(writer io.Writer, overview Overview) {
	watcher := overview.Watcher
	if watcher == nil {
		if overview.StateConfigured {
			fmt.Fprintln(writer, "Watcher: kein aktiver Watcher (keine Lock-Datei)")
		} else {
			fmt.Fprintln(writer, "Watcher: nicht verfügbar (kein State-Pfad konfiguriert)")
		}
		return
	}
	state := "aktiv"
	if !watcher.Active {
		state = "Heartbeat veraltet – möglicherweise beendet oder blockiert"
	}
	fmt.Fprintf(writer, "Watcher: %s (PID %d, gestartet %s, letzter Heartbeat %s (%s))\n",
		state, watcher.PID, formatTimestamp(watcher.StartedAt), formatTimestamp(watcher.Heartbeat), relative(overview.GeneratedAt, watcher.Heartbeat))
}

func skippedCell(value *int) string {
	if value == nil {
		return "k. A."
	}
	return fmt.Sprintf("%d", *value)
}

func retryCell(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.Local().Format("2006-01-02 15:04")
}

func statusLabel(result string) string {
	switch result {
	case "uploaded":
		return "hochgeladen"
	case "duplicate":
		return "Duplikat"
	case "rejected":
		return "abgelehnt"
	case "retry":
		return "Retry"
	case "skipped":
		return "übersprungen"
	case "planned":
		return "geplant"
	case "failed":
		return "fehlgeschlagen"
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
