package dashboard

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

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
	WriteTextColored(writer, overview, false)
}

// WriteTextColored writes the complete human-readable overview.
func WriteTextColored(writer io.Writer, overview Overview, color bool) {
	p := ui.New(writer, color)
	p.Heading("CrowdNFO Dashboard")
	fmt.Fprintf(p.Out, "%s\n", p.Muted("Stand: "+formatTimestamp(overview.GeneratedAt)))
	writeState(p, overview)
	writeLastRun(p, overview)
	p.Section("Uploads")
	writeArtifactTable(p, overview)
	p.Section("Zuletzt verarbeitete Releases:")
	writeHistory(p, overview)
	p.Section("Offene Wiederholungen")
	writeRetries(p, overview)
	p.Section("Watcher")
	writeWatcher(p, overview)
	if len(overview.Warnings) > 0 {
		p.Section("Hinweise")
		for _, warning := range overview.Warnings {
			p.Bullet(warning)
		}
	}
}

func writeState(p *ui.Printer, overview Overview) {
	if !overview.StateConfigured {
		p.Warning("Kein State konfiguriert; Upload-Statistiken sind nicht verfügbar.")
		return
	}
	line := fmt.Sprintf("%d Releases", overview.TotalReleases)
	if overview.LastActivity != nil {
		line += fmt.Sprintf(" · letzte Aktivität: %s (%s)", formatTimestamp(*overview.LastActivity), relative(overview.GeneratedAt, *overview.LastActivity))
	} else {
		line += " · keine Aktivität gespeichert"
	}
	fmt.Fprintf(p.Out, "  State: %s\n", line)
}

func writeLastRun(p *ui.Printer, overview Overview) {
	run := overview.LastRun
	if run == nil {
		if overview.StatusConfigured {
			p.Warning("Letzter Lauf: keine Daten (Statusbericht fehlt oder ist unlesbar, siehe Hinweise)")
		} else {
			fmt.Fprintln(p.Out, p.Muted("Letzter Lauf: nicht verfügbar (status_file ist nicht konfiguriert)"))
		}
		return
	}
	dryRun := ""
	if run.DryRun {
		dryRun = " · Dry-Run"
	}
	p.Label("Letzter Lauf:", fmt.Sprintf("%s (%s, %s%s)",
		formatTimestamp(run.GeneratedAt), run.Mode, p.Status(run.Result), dryRun))
	p.Label("Gefunden", fmt.Sprintf("%d NFO-Dateien, %d gültige Releases", run.FoundNFOs, run.ValidReleases))
	p.Label("Ergebnis", fmt.Sprintf("hochgeladen %d · Duplikate %d · abgelehnt %d · übersprungen %d · fehlgeschlagen %d · offene Retries %d",
		run.Uploaded, run.Duplicates, run.Rejected, run.Skipped, run.Failed, run.PendingRetries))
	if run.SkippedNFOs > 0 {
		p.Bullet(fmt.Sprintf("Übersprungene NFO-Dateien im letzten Lauf: %d", run.SkippedNFOs))
	}
}

func writeArtifactTable(p *ui.Printer, overview Overview) {
	if !overview.StateConfigured {
		p.Muted("keine State-Daten konfiguriert")
		return
	}
	headers := []string{"Art", "Hochgeladen", "Duplikate", "Abgelehnt", "Fehlgeschlagen", "Versuche", "Übersprungen*", "Nächster Retry"}
	rows := make([][]string, 0, len(overview.Artifacts)+1)
	for _, artifact := range overview.Artifacts {
		rows = append(rows, []string{
			artifact.Name,
			fmt.Sprintf("%d", artifact.Uploaded),
			fmt.Sprintf("%d", artifact.Duplicates),
			fmt.Sprintf("%d", artifact.Rejected),
			fmt.Sprintf("%d", artifact.Failed),
			fmt.Sprintf("%d", artifact.Attempts),
			skippedCell(artifact.Skipped),
			retryCell(artifact.NextRetry),
		})
	}
	rows = append(rows, []string{
		overview.Totals.Name,
		fmt.Sprintf("%d", overview.Totals.Uploaded),
		fmt.Sprintf("%d", overview.Totals.Duplicates),
		fmt.Sprintf("%d", overview.Totals.Rejected),
		fmt.Sprintf("%d", overview.Totals.Failed),
		fmt.Sprintf("%d", overview.Totals.Attempts),
		skippedCell(overview.Totals.Skipped),
		retryCell(overview.Totals.NextRetry),
	})
	p.Table(headers, rows, []bool{false, true, true, true, true, true, true, false})
	p.Muted("* Übersprungen stammt aus dem letzten Statusbericht; der State speichert diesen Zustand nicht. k. A. = keine Daten.")
	p.Muted("Fehlgeschlagen/Versuche zählen nur offene Wiederholungen, nicht die gesamte Historie.")
}

// WriteHistory writes the recently processed releases.
func WriteHistory(writer io.Writer, overview Overview) {
	writeHistory(ui.New(writer, false), overview)
}

func writeHistory(p *ui.Printer, overview Overview) {
	if len(overview.Recent) == 0 {
		fmt.Fprintln(p.Out, p.Muted("keine Einträge"))
		return
	}
	rows := make([][]string, 0, len(overview.Recent))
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
		rows = append(rows, []string{clip(release.Name, 48), formatTimestamp(release.LastActivity), status})
	}
	p.Table([]string{"Release", "Zuletzt", "Status"}, rows, []bool{false, false, false})
}

// WriteRetries writes the open retries and their next attempt time.
func WriteRetries(writer io.Writer, overview Overview) {
	writeRetries(ui.New(writer, false), overview)
}

func writeRetries(p *ui.Printer, overview Overview) {
	line := fmt.Sprintf("Offene Wiederholungen: %d", overview.OpenRetryCount)
	if overview.NextRetry != nil {
		line += fmt.Sprintf(" · nächster Versuch: %s (%s)", formatTimestamp(*overview.NextRetry), relative(overview.GeneratedAt, *overview.NextRetry))
	}
	if overview.OpenRetryCount > len(overview.OpenRetries) {
		line += fmt.Sprintf(" · zeige %d von %d", len(overview.OpenRetries), overview.OpenRetryCount)
	}
	if overview.OpenRetryCount == 0 {
		p.Success(line)
		return
	}
	p.Warning(line)
	for _, retry := range overview.OpenRetries {
		fmt.Fprintf(p.Out, "  %s %s · %s · Versuche: %d · nächster Versuch: %s (%s)\n",
			p.Red("!"), retry.Release, retry.Artifact, retry.Attempts,
			formatTimestamp(retry.NextAttempt), relative(overview.GeneratedAt, retry.NextAttempt))
		if retry.LastError != "" {
			fmt.Fprintf(p.Out, "    %s\n", p.Muted("Fehler: "+retry.LastError))
		}
	}
}

func writeWatcher(p *ui.Printer, overview Overview) {
	watcher := overview.Watcher
	if watcher == nil {
		if overview.StateConfigured {
			fmt.Fprintln(p.Out, p.Muted("kein aktiver Watcher (keine Lock-Datei)"))
		} else {
			fmt.Fprintln(p.Out, p.Muted("nicht verfügbar (kein State-Pfad konfiguriert)"))
		}
		return
	}
	state := "aktiv"
	if watcher.Active {
		p.Label("Status", p.Status("active"))
	} else {
		state = "Heartbeat veraltet – möglicherweise beendet oder blockiert"
		p.Label("Status", p.Yellow(state))
	}
	p.Label("PID", fmt.Sprintf("%d", watcher.PID))
	p.Label("Gestartet", formatTimestamp(watcher.StartedAt))
	p.Label("Letzter Heartbeat", fmt.Sprintf("%s (%s)", formatTimestamp(watcher.Heartbeat), relative(overview.GeneratedAt, watcher.Heartbeat)))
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
