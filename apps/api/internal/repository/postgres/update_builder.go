package postgres

import (
	"strconv"
	"strings"
)

// updateBuilder assembles the SET list of a partial UPDATE from the fields a
// PATCH actually carried. Column names are always literals from this package;
// only values travel as parameters.
type updateBuilder struct {
	sets []string
	args []any
}

func (b *updateBuilder) set(column string, value any) {
	b.args = append(b.args, value)
	b.sets = append(b.sets, column+" = $"+strconv.Itoa(len(b.args)))
}

// setCast is set with an explicit SQL cast, for text values bound to a typed
// column (e.g. "07:30" into TIME).
func (b *updateBuilder) setCast(column string, value any, sqlType string) {
	b.args = append(b.args, value)
	b.sets = append(b.sets, column+" = $"+strconv.Itoa(len(b.args))+"::"+sqlType)
}

func (b *updateBuilder) raw(expr string) { b.sets = append(b.sets, expr) }

func (b *updateBuilder) empty() bool { return len(b.sets) == 0 }

// where appends the scoping arguments and returns the full statement.
func (b *updateBuilder) build(table string, where map[string]any, order []string) (string, []any) {
	var conds []string
	for _, col := range order {
		b.args = append(b.args, where[col])
		conds = append(conds, col+" = $"+strconv.Itoa(len(b.args)))
	}
	sql := "UPDATE " + table + " SET " + strings.Join(b.sets, ", ") + " WHERE " + strings.Join(conds, " AND ")
	return sql, b.args
}
