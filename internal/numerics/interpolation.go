// Package numerics implements the methods from tasks 6.3–6.5, variant 9.
package numerics

import (
	"fmt"
	"math"
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type InterpolationInput struct {
	Mode        string    `json:"mode"`
	Nodes       []Point   `json:"nodes"`
	Grid        []float64 `json:"grid"`
	Degree      int       `json:"degree"`
	Reference   bool      `json:"reference"`
	Expression  string    `json:"expression"`
	UseFunction bool      `json:"useFunction"`
}
type InterpolationRow struct {
	X           float64  `json:"x"`
	Value       *float64 `json:"value,omitempty"`
	First       *float64 `json:"first,omitempty"`
	Second      *float64 `json:"second,omitempty"`
	Exact       *float64 `json:"exact,omitempty"`
	ExactFirst  *float64 `json:"exactFirst,omitempty"`
	ExactSecond *float64 `json:"exactSecond,omitempty"`
	Error       *float64 `json:"error,omitempty"`
	ErrorFirst  *float64 `json:"errorFirst,omitempty"`
	ErrorSecond *float64 `json:"errorSecond,omitempty"`
	Start       int      `json:"start"`
	End         int      `json:"end"`
}
type InterpolationResult struct {
	Mode       string             `json:"mode"`
	Rows       []InterpolationRow `json:"rows"`
	Curve      []InterpolationRow `json:"curve"`
	Nodes      []Point            `json:"nodes"`
	Degree     int                `json:"degree"`
	Reference  bool               `json:"reference"`
	MaxError   [3]float64         `json:"maxError"`
	Expression string             `json:"expression"`
}

func finite(v float64) bool      { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func Function(x float64) float64 { return math.Sqrt(x) + 1 }
func Derivatives(x float64) (float64, float64) {
	return 1 / (2 * math.Sqrt(x)), -1 / (4 * x * math.Sqrt(x))
}

func DefaultInterpolation() InterpolationInput {
	in := InterpolationInput{Degree: 3, Reference: true, Expression: DefaultFunction, UseFunction: true}
	for i := 0; i <= 10; i++ {
		x := 1 + float64(i)/10
		in.Nodes = append(in.Nodes, Point{x, Function(x)})
	}
	for i := 0; i <= 20; i++ {
		in.Grid = append(in.Grid, 1+float64(i)/20)
	}
	return in
}

// newtonCoefficients computes divided differences in the original coordinates.
// No degree-specific cases or coordinate scale are required.
func newtonCoefficients(nodes []Point) []float64 {
	c := make([]float64, len(nodes))
	for i, p := range nodes {
		c[i] = p.Y
	}
	for k := 1; k < len(nodes); k++ {
		for i := len(nodes) - 1; i >= k; i-- {
			c[i] = (c[i] - c[i-1]) / (nodes[i].X - nodes[i-k].X)
		}
	}
	return c
}

// Newton evaluates only the interpolating polynomial.
func Newton(nodes []Point, x float64) float64 {
	c := newtonCoefficients(nodes)
	value := c[len(c)-1]
	for i := len(c) - 2; i >= 0; i-- {
		value = value*(x-nodes[i].X) + c[i]
	}
	return value
}

// NewtonDerivatives evaluates both derivatives. The nested polynomial value
// is an intermediate required by the derivative recurrence, not a separate result.
func NewtonDerivatives(nodes []Point, x float64) (first, second float64) {
	c := newtonCoefficients(nodes)
	value := c[len(c)-1]
	for i := len(c) - 2; i >= 0; i-- {
		second = second*(x-nodes[i].X) + 2*first
		first = first*(x-nodes[i].X) + value
		// Only the next derivative step needs this intermediate.
		if i > 0 {
			value = value*(x-nodes[i].X) + c[i]
		}
	}
	return
}

// UMP, pp. 57 and 75: start at the nearest node on the left (including
// equality). Shift left only when too few nodes remain to the right.
func window(nodes []Point, x float64, degree int) int {
	s := 0
	for s+1 < len(nodes) && nodes[s+1].X <= x {
		s++
	}
	if s > len(nodes)-degree-1 {
		s = len(nodes) - degree - 1
	}
	return s
}

func Interpolate(in InterpolationInput) (InterpolationResult, error) {
	if in.Expression == "" {
		in.Expression = DefaultFunction
	}
	if in.Mode == "" {
		in.Mode = "interpolation"
	}
	if in.Mode != "interpolation" && in.Mode != "differentiation" {
		return InterpolationResult{}, fmt.Errorf("неизвестный режим расчёта")
	}
	out := InterpolationResult{Mode: in.Mode, Degree: in.Degree, Reference: in.Reference, Expression: in.Expression}
	var formula *expression
	if in.Reference || in.UseFunction {
		var err error
		formula, err = compileExpression(in.Expression)
		if err != nil {
			return out, err
		}
	}
	in.Nodes = append([]Point(nil), in.Nodes...)
	if len(in.Nodes) < 2 || len(in.Nodes) > 201 {
		return out, fmt.Errorf("нужно от 2 до 201 исходного узла")
	}
	if in.Degree < 1 || in.Degree > 20 || in.Degree >= len(in.Nodes) {
		return out, fmt.Errorf("степень должна быть от 1 до min(20, число узлов − 1)")
	}
	if len(in.Grid) < 1 || len(in.Grid) > 2001 {
		return out, fmt.Errorf("новая сетка должна содержать от 1 до 2001 узла")
	}
	for i, p := range in.Nodes {
		if in.UseFunction {
			p.Y = formula.scalar(p.X)
			in.Nodes[i].Y = p.Y
		}
		if !finite(p.X) || !finite(p.Y) || math.Abs(p.X) > 1e6 || math.Abs(p.Y) > 1e12 {
			return out, fmt.Errorf("некорректные данные узла %d", i)
		}
		if i > 0 && p.X-in.Nodes[i-1].X < 1e-9 {
			return out, fmt.Errorf("исходные x должны строго возрастать; минимальное расстояние 10⁻⁹")
		}
		if in.Reference && !in.UseFunction {
			f := formula.scalar(p.X)
			if !finite(f) || math.Abs(p.Y-f) > 1e-12*math.Max(1, math.Abs(f)) {
				return out, fmt.Errorf("значения таблицы не совпадают с формулой; включите вычисление y по формуле или отключите сравнение")
			}
		}
	}
	a, b := in.Nodes[0].X, in.Nodes[len(in.Nodes)-1].X
	for _, x := range in.Grid {
		if !finite(x) || x < a || x > b {
			return out, fmt.Errorf("новая сетка должна лежать внутри [%g; %g]", a, b)
		}
	}
	eval := func(x float64) (InterpolationRow, error) {
		s := window(in.Nodes, x, in.Degree)
		row := InterpolationRow{X: x, Start: s, End: s + in.Degree}
		nodes := in.Nodes[s : s+in.Degree+1]
		if in.Mode == "interpolation" {
			value := Newton(nodes, x)
			row.Value = &value
			if !finite(value) {
				return row, fmt.Errorf("переполнение полинома при x = %g", x)
			}
			if in.Reference {
				f := formula.scalar(x)
				if !finite(f) {
					return row, fmt.Errorf("функция не определена при x = %g", x)
				}
				e := math.Abs(value - f)
				row.Exact, row.Error = &f, &e
			}
		} else {
			first, second := NewtonDerivatives(nodes, x)
			row.First, row.Second = &first, &second
			if !finite(first) || !finite(second) {
				return row, fmt.Errorf("переполнение производных при x = %g", x)
			}
			if in.Reference {
				analytic := formula.eval(x)
				f1, f2 := analytic.d, analytic.dd
				if !finite(f1) || !finite(f2) {
					return row, fmt.Errorf("производные не определены при x = %g", x)
				}
				e1, e2 := math.Abs(first-f1), math.Abs(second-f2)
				row.ExactFirst, row.ExactSecond = &f1, &f2
				row.ErrorFirst, row.ErrorSecond = &e1, &e2
			}
		}
		return row, nil
	}
	for _, x := range in.Grid {
		r, e := eval(x)
		if e != nil {
			return out, e
		}
		out.Rows = append(out.Rows, r)
		if in.Reference && in.Mode == "interpolation" {
			out.MaxError[0] = math.Max(out.MaxError[0], *r.Error)
		}
		if in.Reference && in.Mode == "differentiation" {
			out.MaxError[1] = math.Max(out.MaxError[1], *r.ErrorFirst)
			out.MaxError[2] = math.Max(out.MaxError[2], *r.ErrorSecond)
		}
	}
	for i := 0; i <= 400; i++ {
		r, e := eval(a + (b-a)*float64(i)/400)
		if e != nil {
			return out, e
		}
		out.Curve = append(out.Curve, r)
	}
	out.Nodes = append([]Point(nil), in.Nodes...)
	return out, nil
}
