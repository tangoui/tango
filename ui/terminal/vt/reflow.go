package vt

type reflowPoint struct {
	x, y    int
	pending bool
}

// reflow joins wrapped rows, then packs each logical line into the
// target width, keeping position anchors as it writes the new rows.
func (s *Screen) reflow(cols, rows int, points []reflowPoint) {
	oldSB := s.sbLen
	viewport := oldSB - s.offset
	activeAnchor, viewAnchor := len(points)-2, len(points)-1
	points[activeAnchor] = reflowPoint{}
	points[viewAnchor] = reflowPoint{y: viewport - oldSB}
	source := append([]reflowPoint(nil), points...)
	var result []Line
	output := Line{}
	output.clear(cols)
	x := 0
	flush := func(wrapped bool) {
		output.Wrapped = wrapped
		result = append(result, output)
		output = Line{}
		output.clear(cols)
		x = 0
	}
	for y := range oldSB + s.rows {
		line := s.at(y)
		if line.Size != RowSingle {
			// DEC double-width/height lines retain their physical row.
			if x > 0 {
				flush(false)
			}
			limit := max(cols/2, 1)
			output.Size = line.Size
			for _, mark := range line.promptColumns() {
				output.addPrompt(min(mark, limit-1))
			}
			copy(output.Cells[:limit], line.Cells[:min(limit, len(line.Cells))])
			for _, m := range line.combiningMarks() {
				if m.x < limit {
					output.appendCombining(m)
				}
			}
			if output.Cells[limit-1].Width == 2 {
				output.Cells[limit-1] = BlankCell
				output.clearCombining(limit-1, limit)
			}
			for i, p := range source {
				if p.y+oldSB == y {
					points[i] = reflowPoint{x: min(p.x, limit-1), y: len(result)}
				}
			}
			flush(false)
			continue
		}
		end := logicalRowEnd(line, y+1 < oldSB+s.rows)
		marks := line.promptColumns()
		if len(marks) > 0 && !line.Wrapped {
			end = max(end, marks[len(marks)-1])
		}
		for i, p := range source {
			if p.y+oldSB == y && i < activeAnchor {
				target := p.x
				if p.pending {
					target++
				}
				// Cursor anchors in trailing whitespace must still resolve.
				// A wide-character padding slot on a continued row is skipped.
				if !line.Wrapped {
					end = max(end, min(target, s.cols))
				}
			}
		}
		for col := 0; col <= end; {
			if col == end {
				for _, mark := range marks {
					output.addPrompt(min(x+max(mark-col, 0), cols-1))
				}
				for i, p := range source {
					delta := p.x - col
					if p.pending {
						delta++
					}
					if p.y+oldSB == y && delta >= 0 {
						// An insertion point just past a full row must
						// wrap on the next print, even if it was not at
						// the right edge before resizing.
						points[i] = reflowPoint{x: min(x, cols-1), y: len(result), pending: x == cols}
					}
				}
				break
			}
			cell := line.Cells[col]
			width := max(int(cell.Width), 1)
			drawWidth := min(width, cols)
			if x+drawWidth > cols {
				flush(true)
			}
			for len(marks) > 0 && marks[0] < col+width {
				output.addPrompt(x + min(marks[0]-col, drawWidth-1))
				marks = marks[1:]
			}
			for i, p := range source {
				target := p.x
				if p.pending {
					target++
				}
				if p.y+oldSB == y && target >= col && target < col+width {
					points[i] = reflowPoint{x: x + min(target-col, drawWidth-1), y: len(result)}
				}
			}
			cell.Width = uint8(drawWidth)
			output.Cells[x] = cell
			if drawWidth == 2 {
				output.Cells[x+1] = line.Cells[col+1]
			}
			if marks := line.Combining(col); len(marks) != 0 {
				output.appendCombining(combMarks{x: x, r: marks})
			}
			x += drawWidth
			col += width
		}
		if !line.Wrapped {
			flush(false)
		}
	}
	if x > 0 {
		flush(false)
	}
	// Keep the active cursor visible when the new capacity cannot hold
	// every line below it. This matches shrinking the screen by rows.
	end := min(len(result), points[0].y+rows)
	result = result[:end]
	for len(result) > points[activeAnchor].y+rows && len(result) > points[0].y+1 {
		last := &result[len(result)-1]
		if last.Size != RowSingle || last.Wrapped || logicalRowEnd(last, false) != 0 {
			break
		}
		result = result[:len(result)-1]
	}
	for len(result) < rows {
		line := Line{}
		line.clear(cols)
		result = append(result, line)
	}
	sb := len(result) - rows
	dropped := max(0, sb-s.scrollback)
	s.dropped += uint64(dropped)
	if s.offset != 0 {
		s.offset = max(0, sb-points[viewAnchor].y)
	}
	for i := range points {
		points[i].y = min(max(points[i].y-sb, 0), rows-1)
	}
	s.cols, s.rows = cols, rows
	s.setLines(result[dropped:], sb-dropped)
	s.styles.resetBackoff()
}

func logicalRowEnd(line *Line, hasNext bool) int {
	end := len(line.Cells)
	if line.Wrapped && hasNext {
		// When a wide character cannot fit, VT leaves one unwritten
		// padding cell with the same style as that wide character.
		if c := line.Cells[end-1]; c.Rune == 0 && c.Width == 1 {
			return end - 1
		}
		return end
	}
	for end > 0 {
		c := line.Cells[end-1]
		if c.Rune != 0 || c.Style != 0 || c.Width == 0 {
			break
		}
		end--
	}
	return end
}

func resizePrimary(s *Screen, c screenCursor, altSave *savedCursor, cols, rows int) screenCursor {
	if cols == s.cols {
		oldSB, oldDrop := s.sbLen, s.dropped
		savedY, scoY := c.saved.y, c.scoY
		c = resizeScreenCursor(s, c, cols, rows)
		dy := oldSB - s.sbLen - int(s.dropped-oldDrop)
		c.saved.y = min(max(savedY+dy, 0), rows-1)
		c.scoY = min(max(scoY+dy, 0), rows-1)
		if altSave != nil {
			altSave.y = min(max(altSave.y+dy, 0), rows-1)
			altSave.pending = false
		}
		return c
	}
	points := []reflowPoint{{c.x, c.y, c.pending}, {c.saved.x, c.saved.y, c.saved.pending}, {x: c.scoX, y: c.scoY}}
	if altSave != nil {
		points = append(points, reflowPoint{altSave.x, altSave.y, altSave.pending})
	}
	points = append(points, reflowPoint{}, reflowPoint{}) // active top and viewport
	s.reflow(cols, rows, points)
	c.x, c.y, c.pending = points[0].x, points[0].y, points[0].pending
	c.saved.x, c.saved.y, c.saved.pending = points[1].x, points[1].y, points[1].pending
	c.scoX, c.scoY = points[2].x, points[2].y
	if altSave != nil {
		altSave.x, altSave.y, altSave.pending = points[3].x, points[3].y, points[3].pending
	}
	return c
}
