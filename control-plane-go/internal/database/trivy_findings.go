package database

import (
	"context"
	"time"
)

const TrivyFindingPageSize = 25

type TrivyImageFindingsPage struct {
	AssetID    string                 `json:"asset_id"`
	AgentID    string                 `json:"agent_id"`
	ImageName  string                 `json:"image_name"`
	ImportedAt time.Time              `json:"imported_at"`
	Total      int64                  `json:"finding_count"`
	Filtered   int64                  `json:"filtered_count"`
	Page       int64                  `json:"page"`
	PageSize   int                    `json:"page_size"`
	Findings   []TrivyPriorityFinding `json:"findings"`
}

func (db *Database) GetTrivyImageFindings(ctx context.Context, assetID, tenantID string, viewerID *string,
	search, state string, page int64) (TrivyImageFindingsPage, error) {
	query := `
		WITH image AS (` + visibleTrivyImage + `), scans AS (
			SELECT image.id AS asset_id, image.agent_id, image.name AS image_name, s.image_digest, s.imported_at, s.findings
			FROM image JOIN trivy_image_scans s ON s.asset_id = image.id
		), all_findings AS MATERIALIZED (` + trivyFindingView + `), filtered AS MATERIALIZED (
			SELECT * FROM all_findings
			WHERE ($4::text = '' OR strpos(lower(package), lower($4)) > 0 OR strpos(lower(vulnerability_id), lower($4)) > 0)
			  AND ($5::text = '' OR ($5 = 'open' AND exception_id IS NULL) OR ($5 = 'excepted' AND exception_id IS NOT NULL))
		), page AS (
			SELECT * FROM filtered ORDER BY ` + trivyFindingOrder + ` LIMIT $6 OFFSET $7
		)
		SELECT asset_id, agent_id, image_name, imported_at, (SELECT count(*) FROM all_findings),
		       (SELECT count(*) FROM filtered),
		       COALESCE((SELECT jsonb_agg(to_jsonb(p) - 'rank' ORDER BY ` + trivyFindingOrder + `) FROM page p), '[]')
		FROM scans
	`
	result := TrivyImageFindingsPage{Page: page, PageSize: TrivyFindingPageSize}
	err := db.Pool.QueryRow(ctx, query, assetID, tenantID, viewerID, search, state, TrivyFindingPageSize,
		(page-1)*TrivyFindingPageSize).Scan(&result.AssetID, &result.AgentID, &result.ImageName,
		&result.ImportedAt, &result.Total, &result.Filtered, &result.Findings)
	return result, err
}
