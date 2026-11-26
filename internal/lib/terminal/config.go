package terminal

type Strategy int

const (
	// Each new terminal splits the last added one exactly in half,
	// alternating vertical and horizontal splits.
	//
	// Examples
	//
	// With 0 terminals - draw nothing
	//
	// With 1 terminal it is drawn full screen
	//
	// With 2 terminals it looks like this:
	// | 1 | 2 |
	//
	// With three terminals it looks like this:
	// |   | 2 |
	// | 1 |   |
	// |   | 3 |
	//
	// With four terminals it looks like this:
	// |       |   2   |
	// |   1   |       |
	// |       | 3 | 4 |
	//
	GoldenRatio Strategy = iota

	// Examples
	//
	// With 0 terminals - draw nothing
	//
	// With 1 terminal it is drawn full screen
	//
	// With 2 terminals it looks like this:
	// | 1 | 2 |
	//
	// With three terminals it looks like this:
	// | 1 | 2 |
	// |   3   |
	//
	// With four terminals it looks like this:
	// |   1   |   2   |
	// |   3   |   4   |
	//
	// And so on: we try to fit the maximum number of terminals into the window
	MaxFit
)

// Config configures the terminals model.
type Config struct {
	Strategy Strategy

	// MaxPanelsPerTab limits the number of panes on a single tab.
	// When the limit is reached, the next Add automatically creates a new
	// tab. A value <= 0 disables the limit (all panes on one
	// tab).
	MaxPanelsPerTab int
}
