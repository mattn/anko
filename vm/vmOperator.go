package vm

import (
	"reflect"
	"strings"

	"github.com/mattn/anko/ast"
)

// invokeOperator evaluates one Operator.
func (runInfo *runInfoStruct) invokeOperator() {
	switch operator := runInfo.operator.(type) {

	// BinaryOperator
	case *ast.BinaryOperator:
		runInfo.invokeBinaryOperator(operator)

	// ComparisonOperator
	case *ast.ComparisonOperator:
		runInfo.invokeComparisonOperator(operator)

	// AddOperator
	case *ast.AddOperator:
		runInfo.invokeAddOperator(operator)

	// MultiplyOperator
	case *ast.MultiplyOperator:
		runInfo.invokeMultiplyOperator(operator)

	default:
		runInfo.err = newStringError(operator, "unknown operator")
		runInfo.rv = nilValue

	}
}

// invokeBinaryOperator evaluates a logical and/or operator.
func (runInfo *runInfoStruct) invokeBinaryOperator(operator *ast.BinaryOperator) {
	runInfo.expr = operator.LHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}

	switch operator.Operator {
	case "||":
		if toBool(runInfo.rv) {
			runInfo.rv = trueValue
			return
		}
	case "&&":
		if !toBool(runInfo.rv) {
			runInfo.rv = falseValue
			return
		}
	default:
		runInfo.err = newStringError(operator, "unknown operator")
		runInfo.rv = nilValue
		return
	}

	runInfo.expr = operator.RHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}

	if toBool(runInfo.rv) {
		runInfo.rv = trueValue
	} else {
		runInfo.rv = falseValue
	}
}

// invokeComparisonOperator evaluates a comparison operator.
func (runInfo *runInfoStruct) invokeComparisonOperator(operator *ast.ComparisonOperator) {
	runInfo.expr = operator.LHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}
	lhsV := runInfo.rv

	runInfo.expr = operator.RHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}

	var result bool
	switch operator.Operator {
	case "==":
		result = equal(lhsV, runInfo.rv)
	case "!=":
		result = !equal(lhsV, runInfo.rv)
	case "<":
		// integers are compared as integers to keep full int64 precision
		if isIntKind(lhsV) && isIntKind(runInfo.rv) {
			result = lhsV.Int() < runInfo.rv.Int()
		} else if isTextPair(lhsV, runInfo.rv) {
			result = lhsV.String() < runInfo.rv.String()
		} else {
			result = toFloat64(lhsV) < toFloat64(runInfo.rv)
		}
	case "<=":
		if isIntKind(lhsV) && isIntKind(runInfo.rv) {
			result = lhsV.Int() <= runInfo.rv.Int()
		} else if isTextPair(lhsV, runInfo.rv) {
			result = lhsV.String() <= runInfo.rv.String()
		} else {
			result = toFloat64(lhsV) <= toFloat64(runInfo.rv)
		}
	case ">":
		if isIntKind(lhsV) && isIntKind(runInfo.rv) {
			result = lhsV.Int() > runInfo.rv.Int()
		} else if isTextPair(lhsV, runInfo.rv) {
			result = lhsV.String() > runInfo.rv.String()
		} else {
			result = toFloat64(lhsV) > toFloat64(runInfo.rv)
		}
	case ">=":
		if isIntKind(lhsV) && isIntKind(runInfo.rv) {
			result = lhsV.Int() >= runInfo.rv.Int()
		} else if isTextPair(lhsV, runInfo.rv) {
			result = lhsV.String() >= runInfo.rv.String()
		} else {
			result = toFloat64(lhsV) >= toFloat64(runInfo.rv)
		}
	default:
		runInfo.err = newStringError(operator, "unknown operator")
		runInfo.rv = nilValue
		return
	}

	if result {
		runInfo.rv = trueValue
	} else {
		runInfo.rv = falseValue
	}
}

// isTextPair reports whether both values are strings and at least one of them is not a number.
// Such a pair is ordered as strings, "10" and "9" are still ordered as numbers.
func isTextPair(lhsV, rhsV reflect.Value) bool {
	if lhsV.Kind() != reflect.String || rhsV.Kind() != reflect.String {
		return false
	}
	if _, err := tryToFloat64(lhsV); err != nil {
		return true
	}
	_, err := tryToFloat64(rhsV)
	return err != nil
}

// invokeAddOperator evaluates an add operator.
func (runInfo *runInfoStruct) invokeAddOperator(operator *ast.AddOperator) {
	runInfo.expr = operator.LHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}
	lhsV := runInfo.rv

	runInfo.expr = operator.RHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}

	switch operator.Operator {
	case "+":
		lhsKind := lhsV.Kind()
		rhsKind := runInfo.rv.Kind()

		if lhsKind == reflect.Slice || lhsKind == reflect.Array {
			if rhsKind == reflect.Slice || rhsKind == reflect.Array {
				// append slice to slice
				runInfo.rv, runInfo.err = appendSlice(operator, lhsV, runInfo.rv)
				return
			}
			// try to append rhs non-slice to lhs slice
			runInfo.rv, runInfo.err = convertReflectValueToType(runInfo.rv, lhsV.Type().Elem())
			if runInfo.err != nil {
				runInfo.err = newStringError(operator, "invalid type conversion")
				runInfo.rv = nilValue
				return
			}
			runInfo.rv = reflect.Append(lhsV, runInfo.rv)
			return
		}
		if rhsKind == reflect.Slice || rhsKind == reflect.Array {
			// can not append rhs slice to lhs non-slice
			runInfo.err = newStringError(operator, "invalid type conversion")
			runInfo.rv = nilValue
			return
		}

		kind := precedenceOfKinds(lhsKind, rhsKind)
		switch kind {
		case reflect.String:
			runInfo.rv = reflect.ValueOf(toString(lhsV) + toString(runInfo.rv))
		case reflect.Float64, reflect.Float32:
			runInfo.rv = float64Value(toFloat64(lhsV) + toFloat64(runInfo.rv))
		default:
			runInfo.rv = int64Value(toInt64(lhsV) + toInt64(runInfo.rv))
		}

	case "-":
		switch lhsV.Kind() {
		case reflect.Float64, reflect.Float32:
			runInfo.rv = float64Value(toFloat64(lhsV) - toFloat64(runInfo.rv))
			return
		}
		switch runInfo.rv.Kind() {
		case reflect.Float64, reflect.Float32:
			runInfo.rv = float64Value(toFloat64(lhsV) - toFloat64(runInfo.rv))
		default:
			runInfo.rv = int64Value(toInt64(lhsV) - toInt64(runInfo.rv))
		}

	case "|":
		runInfo.rv = int64Value(toInt64(lhsV) | toInt64(runInfo.rv))
	default:
		runInfo.err = newStringError(operator, "unknown operator")
		runInfo.rv = nilValue
	}
}

// invokeMultiplyOperator evaluates a multiply operator.
func (runInfo *runInfoStruct) invokeMultiplyOperator(operator *ast.MultiplyOperator) {
	runInfo.expr = operator.LHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}
	lhsV := runInfo.rv

	runInfo.expr = operator.RHS
	runInfo.invokeExpr()
	if runInfo.err != nil {
		return
	}
	if runInfo.rv.Kind() == reflect.Interface && !runInfo.rv.IsNil() {
		runInfo.rv = runInfo.rv.Elem()
	}

	switch operator.Operator {
	case "*":
		if lhsV.Kind() == reflect.String && (runInfo.rv.Kind() == reflect.Int || runInfo.rv.Kind() == reflect.Int32 || runInfo.rv.Kind() == reflect.Int64) {
			count := toInt64(runInfo.rv)
			if count < 0 {
				runInfo.err = newStringError(operator, "negative repeat count")
				runInfo.rv = nilValue
				return
			}
			runInfo.rv = reflect.ValueOf(strings.Repeat(toString(lhsV), int(count)))
			return
		}
		if lhsV.Kind() == reflect.Float64 || runInfo.rv.Kind() == reflect.Float64 {
			runInfo.rv = float64Value(toFloat64(lhsV) * toFloat64(runInfo.rv))
			return
		}
		runInfo.rv = int64Value(toInt64(lhsV) * toInt64(runInfo.rv))
	case "/":
		runInfo.rv = float64Value(toFloat64(lhsV) / toFloat64(runInfo.rv))
	case "%":
		rhs := toInt64(runInfo.rv)
		if rhs == 0 {
			runInfo.err = newStringError(operator, "integer divide by zero")
			runInfo.rv = nilValue
			return
		}
		runInfo.rv = int64Value(toInt64(lhsV) % rhs)
	case ">>":
		runInfo.rv = int64Value(toInt64(lhsV) >> uint64(toInt64(runInfo.rv)))
	case "<<":
		runInfo.rv = int64Value(toInt64(lhsV) << uint64(toInt64(runInfo.rv)))
	case "&":
		runInfo.rv = int64Value(toInt64(lhsV) & toInt64(runInfo.rv))

	default:
		runInfo.err = newStringError(operator, "unknown operator")
		runInfo.rv = nilValue
	}
}
