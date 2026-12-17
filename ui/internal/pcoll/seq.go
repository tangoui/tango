// Package pcoll implements immutable collections shared by reactive snapshots.
package pcoll

// Seq is a persistent order statistic sequence. Its zero value is empty.
// Indexed collections use Order directly to obtain stable leaf IDs.
type Seq[T any] struct{ Order[T] }

func FromSlice[T any](items []T) Seq[T] { return Seq[T]{NewOrder(items)} }

func (s Seq[T]) Insert(i int, value T) Seq[T] {
	edit := s.Edit(nil)
	edit.Insert(i, value)
	return Seq[T]{edit.Freeze()}
}

func (s Seq[T]) Delete(i int) Seq[T] {
	edit := s.Edit(nil)
	edit.Delete(i)
	return Seq[T]{edit.Freeze()}
}

func (s Seq[T]) Set(i int, value T) Seq[T] {
	edit := s.Edit(nil)
	edit.Set(i, value)
	return Seq[T]{edit.Freeze()}
}
