package actions

import (
	"fmt"
	"log/slog"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// ReportSyncAction fetches the attack report list and parses new reports
// for farm targets, storing results in the DB. It is a global periodic
// action called directly by the engine — not a per-village scheduler Action.
type ReportSyncAction struct {
	client  *httpclient.Client
	targets *repositories.FarmTargetRepository
	reports *repositories.FarmReportRepository
}

func NewReportSyncAction(
	client *httpclient.Client,
	targets *repositories.FarmTargetRepository,
	reports *repositories.FarmReportRepository,
) *ReportSyncAction {
	return &ReportSyncAction{client: client, targets: targets, reports: reports}
}

// Sync fetches and processes attack reports. villages must be non-empty;
// the first village's ID is used to construct the report URL.
func (r *ReportSyncAction) Sync(villages []*game.Village) {
	if len(villages) == 0 {
		return
	}
	villageID := villages[0].ID

	html, err := r.client.Get(fmt.Sprintf("/game.php?village=%d&screen=report&mode=attack", villageID))
	if err != nil {
		slog.Warn("report sync: fetch list failed", "err", err)
		return
	}

	reportIDs := parser.ParseReportList(html)
	if len(reportIDs) == 0 {
		return
	}

	allTargets, err := r.targets.All()
	if err != nil {
		slog.Warn("report sync: load targets failed", "err", err)
		return
	}
	targetSet := make(map[int64]bool, len(allTargets))
	for _, t := range allTargets {
		targetSet[t.GameID] = true
	}

	for _, reportID := range reportIDs {
		exists, err := r.reports.Exists(reportID)
		if err != nil {
			slog.Warn("report sync: exists check failed", "id", reportID, "err", err)
			continue
		}
		if exists {
			continue
		}

		reportHTML, err := r.client.Get(fmt.Sprintf("/game.php?village=%d&screen=report&view=%d", villageID, reportID))
		if err != nil {
			slog.Warn("report sync: fetch report failed", "id", reportID, "err", err)
			continue
		}

		detail, ok := parser.ParseReport(reportHTML)
		if !ok {
			slog.Debug("report sync: could not parse report", "id", reportID)
			continue
		}

		if !targetSet[detail.TargetGameID] {
			// Not one of our farm targets — store the report ID anyway to avoid re-fetching.
			if err := r.reports.Insert(&storage.FarmReport{
				TargetGameID: detail.TargetGameID,
				ReportID:     reportID,
				ReportedAt:   time.Now(),
			}); err != nil {
				slog.Debug("report sync: failed to mark non-target report as seen", "id", reportID, "err", err)
			}
			continue
		}

		report := &storage.FarmReport{
			TargetGameID: detail.TargetGameID,
			ReportID:     reportID,
			ReportedAt:   time.Now(),
			LootWood:     detail.LootWood,
			LootClay:     detail.LootClay,
			LootIron:     detail.LootIron,
			OwnSent:      detail.OwnSent,
			OwnLost:      detail.OwnLost,
			HasDefenders: detail.HasDefenders,
		}
		if err := r.reports.Insert(report); err != nil {
			slog.Warn("report sync: insert failed", "id", reportID, "err", err)
			continue
		}

		if detail.OwnSent > 0 && float64(detail.OwnLost)/float64(detail.OwnSent) > 0.05 {
			slog.Info("report sync: blocking target due to high losses", "target", detail.TargetGameID,
				"sent", detail.OwnSent, "lost", detail.OwnLost)
			if err := r.targets.BlockTarget(detail.TargetGameID); err != nil {
				slog.Warn("report sync: block target failed", "id", detail.TargetGameID, "err", err)
			}
		}
	}

	if err := r.reports.DeleteOlderThan(time.Now().Add(-30 * 24 * time.Hour)); err != nil {
		slog.Warn("report sync: prune old reports failed", "err", err)
	}
}
