package raster

import (
	"math"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// hatchCoverage returns how much of a pixel is covered by the lines of a brush.
func hatchCoverage(b *play.Brush, x, y int) float64 {
	fx, fy := float64(x)+0.5, float64(y)+0.5
	switch b.Hatch {
	case wmf.HatchHorizontal:
		return lineCoverage(fy, b.Scale)
	case wmf.HatchVertical:
		return lineCoverage(fx, b.Scale)
	case wmf.HatchFDiagonal:
		return lineCoverage(fx-fy, b.Scale)
	case wmf.HatchBDiagonal:
		return lineCoverage(fx+fy, b.Scale)
	case wmf.HatchCross:
		return max(lineCoverage(fx, b.Scale), lineCoverage(fy, b.Scale))
	case wmf.HatchDiagCross:
		return max(lineCoverage(fx-fy, b.Scale), lineCoverage(fx+fy, b.Scale))
	}
	return 1
}

// lineCoverage returns the coverage at a position across lines that are width
// thick and 8*width apart.
func lineCoverage(v, width float64) float64 {
	period := 8 * width
	// The first line covers the fourth of eight steps.
	d := math.Abs(math.Remainder(v-3.5*width, period))
	return min(max(width/2+0.5-d, 0), 1)
}
