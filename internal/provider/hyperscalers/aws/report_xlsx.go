// This file is the .xlsx companion renderer for the AWS report model:
// one sheet per report table, each complete, whichever table made the
// companion necessary.
package aws

import (
	"context"
	"io"

	"go.osirisjson.org/consumers/internal/render/xlsx"
)

// XLSXRenderer renders a ReportModel as a multi-sheet .xlsx workbook.
// The zero value is not usable; construct one with NewXLSXRenderer.
type XLSXRenderer struct{ model ReportModel }

// NewXLSXRenderer returns a renderer for model.
func NewXLSXRenderer(model ReportModel) *XLSXRenderer { return &XLSXRenderer{model: model} }

// Render writes the .xlsx workbook to w.
func (r *XLSXRenderer) Render(ctx context.Context, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var sheets []xlsx.Sheet
	for _, t := range r.model.tables() {
		sheets = append(sheets, xlsx.Sheet{Name: t.Title, Header: t.Header, Rows: t.Rows})
	}
	return xlsx.Write(w, sheets)
}
