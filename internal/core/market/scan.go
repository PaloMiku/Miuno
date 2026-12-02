/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package market

import (
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// itemRow is the row of the card of a resource, as the compiled queries read
// it.
//
// The queries of the market hold the same columns in the same order, so the
// row of a lookup and the row of a list are the one shape.
type itemRow struct {
	ID            string
	UserID        string
	Kind          string
	Slug          string
	Name          string
	Description   string
	CreatedAt     pgtype.Timestamptz
	UpdatedAt     pgtype.Timestamptz
	State         string
	Downloads     int32
	SHA256        string
	Size          int32
	CSS           string
	LikeCount     int32
	FavoriteCount int32
	SourceURL     string
	CoverURL      string
	Images        []byte
	Preview       []byte
}

// itemOf lays a row of the market out.
func itemOf(row itemRow) (*Item, error) {
	item := &Item{
		ID:            row.ID,
		UserID:        row.UserID,
		Kind:          row.Kind,
		Slug:          row.Slug,
		Name:          row.Name,
		Description:   row.Description,
		CreatedAt:     sqlc.Moment(row.CreatedAt).UnixMilli(),
		UpdatedAt:     sqlc.Moment(row.UpdatedAt).UnixMilli(),
		State:         row.State,
		Downloads:     int(row.Downloads),
		SHA256:        row.SHA256,
		Size:          int(row.Size),
		CSS:           row.CSS,
		LikeCount:     int(row.LikeCount),
		FavoriteCount: int(row.FavoriteCount),
		SourceURL:     row.SourceURL,
		CoverURL:      row.CoverURL,
	}
	if err := item.fill(row.Images, row.Preview); err != nil {
		return nil, err
	}
	return item, nil
}

// fill lays the trailing columns of a row into the resource.
//
// The pictures and the colours of a theme are held in columns of JSON, and a
// column that holds nothing is read as no value rather than as a failure, so
// that a row that was written before the columns were there reads the way a
// row written after them reads.
func (item *Item) fill(images, preview []byte) error {
	item.Images = []string{}
	if len(images) > 0 {
		if err := json.Unmarshal(images, &item.Images); err != nil {
			return err
		}
	}
	if len(preview) > 0 && string(preview) != "null" {
		if err := json.Unmarshal(preview, &item.Preview); err != nil {
			return err
		}
	}
	return nil
}
