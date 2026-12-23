package image

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// namedLines is the length of the shorter side for names of resolutions.
var namedLines = map[string]int{
	"qvga": 240, "nhd": 360, "vga": 480, "sd": 480, "svga": 600,
	"hd": 720, "hdready": 720, "xga": 768, "wxga": 800, "hd+": 900,
	"sxga": 1024, "fhd": 1080, "fullhd": 1080, "uxga": 1200, "wuxga": 1200,
	"2k": 1440, "qhd": 1440, "wqhd": 1440, "quadhd": 1440, "wqxga": 1600,
	"4k": 2160, "uhd": 2160, "4kuhd": 2160, "ultrahd": 2160, "5k": 2880,
	"8k": 4320, "8kuhd": 4320,
}

var (
	resolutionPattern = regexp.MustCompile(`^(>=|<=|>|<|=)?(.+)$`)
	dimensionsPattern = regexp.MustCompile(`^(\d{1,6})?x(\d{1,6})?$`)
	linesPattern      = regexp.MustCompile(`^(\d{3,5})[pi]?$`)
	megapixelsPattern = regexp.MustCompile(`^(\d{1,4}(?:\.\d{1,2})?)mp$`)
	// People write 1920×1080 and "Full HD", or leave the keyboard in Cyrillic.
	resolutionCleaner = strings.NewReplacer(" ", "", "_", "", "-", "", "×", "x", "*", "x", "х", "x", "≥", ">=", "≤", "<=", "к", "k", "р", "p")
)

// resolutionCondition turns the value of a resolution: filter into SQL.
//
//	1920x1080, 1920x, x1080  this width and height
//	hd, 1080p, 4k            the shorter side has at least as many pixels, so
//	                         that portrait images count too
//	2mp                      at least as many megapixels
//
// A comparison before the value replaces the default: `<hd`, `>=1920x1080`.
func resolutionCondition(value string) (string, []any, error) {
	match := resolutionPattern.FindStringSubmatch(resolutionCleaner.Replace(strings.ToLower(value)))
	unknown := fmt.Errorf("unknown resolution %q", value)
	if match == nil {
		return "", nil, unknown
	}
	comparison, size := match[1], match[2]

	if dimensions := dimensionsPattern.FindStringSubmatch(size); dimensions != nil && size != "x" {
		var columns []string
		var args []any
		for i, column := range []string{"image_metadata.width", "image_metadata.height"} {
			if pixels, err := strconv.Atoi(dimensions[i+1]); err == nil {
				columns = append(columns, column)
				args = append(args, pixels)
			}
		}
		all := func(operator string) string {
			conditions := make([]string, 0, len(columns))
			for _, column := range columns {
				conditions = append(conditions, column+" "+operator+" ?")
			}
			return "(" + strings.Join(conditions, " AND ") + ")"
		}
		switch comparison {
		case "", "=":
			return all("="), args, nil
		case ">=", "<=":
			return all(comparison), args, nil
		default:
			// Larger means at least as large in both directions, but not equal.
			return "(" + all(comparison+"=") + " AND NOT " + all("=") + ")", append(args, args...), nil
		}
	}

	if comparison == "" {
		comparison = ">="
	}
	if megapixels := megapixelsPattern.FindStringSubmatch(size); megapixels != nil {
		count, err := strconv.ParseFloat(megapixels[1], 64)
		if err != nil {
			return "", nil, unknown
		}
		return "(image_metadata.width * image_metadata.height " + comparison + " ?)", []any{int64(count * 1_000_000)}, nil
	}
	lines, ok := namedLines[size]
	if number := linesPattern.FindStringSubmatch(size); number != nil {
		lines, _ = strconv.Atoi(number[1])
		ok = true
	}
	if !ok {
		return "", nil, unknown
	}
	return "(LEAST(image_metadata.width, image_metadata.height) " + comparison + " ?)", []any{lines}, nil
}

// normalizeFormat returns the format the way it is stored.
func normalizeFormat(value string) string {
	if format, err := ParseFormat(value); err == nil {
		return format.String()
	}
	return strings.ToLower(strings.TrimPrefix(value, "."))
}
