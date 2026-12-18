# Mica language reference

Mica is a small dynamically typed scripting language. Every statement ends with `;`. Comments start with `//` and run to the end of the line.

## Values and types

| Type | Examples | Notes |
| --- | --- | --- |
| Number | `0`, `42`, `3.5`, `-7` | All numbers are IEEE-754 `float64`. Whole numbers print without `.0`. |
| String | `"hello"`, `"line\nbreak"` | Double quotes only; escapes `\n`, `\t`, `\r`, `\"`, `\\`. Immutable. Not indexable. |
| Boolean | `true`, `false` | Produced by comparisons and logical operators. |
| Nil | `nil` | Default return value, missing map key, uninitialised array slot behavior is not exposed. |
| Array | `[1, "two", true]` | Ordered, mutable, zero-based index get and set. |
| Map | `{"a": 1, "b": 2}` | String keys only. Reading a missing key returns `nil`. |
| Function | `fn(x) { return x; }` | First-class value; closures capture variables by reference. |
| Builtin | `print`, `len`, ... | Native function values. |

Truthiness: `false` and `nil` are falsey. `0` and `""` are truthy. Comparison of incompatible types is a runtime error except `==` and `!=`, which are false/true for different types.

## Variables and scope

```mica
let count = 0;        // declare in the current block
count = count + 1;    // assign to an existing binding
```

- `let` creates a new binding in the innermost block (`{ ... }`, function body, loop body).
- Assignment changes the nearest existing binding; assigning an undeclared name is a compile error.
- Shadowing in an inner block is allowed.
- Functions can refer to globals declared later in the file? No: names must be declared before use, so define helpers before calling them.

## Operators

From lowest to highest precedence:

| Precedence | Operators | Notes |
| --- | --- | --- |
| 1 | `or` | Short-circuit logical OR |
| 2 | `and` | Short-circuit logical AND |
| 3 | `not` | Unary logical NOT. Binds looser than comparisons, so `not a == b` means `not (a == b)`. |
| 4 | `==` `!=` | Equality; different types are not equal |
| 5 | `<` `<=` `>` `>=` | Numbers or two strings |
| 6 | `+` `-` | Numbers, or string concatenation with `+` |
| 7 | `*` `/` `%` | Numbers; `/` is float division; `%` uses `math.Mod` |
| 8 | unary `-` | Numeric negation |
| 9 | call `f(x)`, index `a[i]` | Postfix |

Division or modulo by zero is a runtime error. Using `+` with mismatched types (number + string) is a runtime error; call `str()` first.

## Statements

```mica
let x = 1;
x = 2;

if (x > 1) {
  print("big");
} else if (x == 1) {
  print("one");
} else {
  print("small");
}

while (x < 10) {
  x = x + 1;
  if (x == 5) { continue; }
  if (x == 8) { break; }
}

for (let i = 0; i < 3; i = i + 1) {
  print(i);
}

for (let item in [10, 20, 30]) {
  print(item);
}

fn add(a, b) {
  return a + b;
}

let anon = fn(x) { return x * 2; };
```

- `for (let name in iterable) { ... }` iterates arrays (values) and strings (one-character strings). Iterating a map directly is a runtime error; use `keys(map)` to get its keys in insertion order.
- `break` and `continue` apply to the innermost loop.
- An expression statement evaluates and discards its value; in the REPL the value of a trailing expression statement is printed.
- Functions without an explicit `return` return `nil`. Returning a value from the top level is a compile error.

### Functions and closures

- Named functions (`fn name(a, b) { ... }`) and anonymous functions (`fn(a) { ... }`) are both values.
- Calls check arity at runtime. Recursion works; maximum call depth is 256.
- Inner functions capture variables from enclosing functions by reference. Mutations made after capture are visible to both the inner function and the enclosing scope.
- Functions are not hoisted; a function must be declared before it is called.

## Builtins

| Builtin | Behavior |
| --- | --- |
| `print(...)` | Formats each argument, joins with a single space and writes a newline. Returns `nil`. |
| `len(x)` | Length of a string (bytes), array or map. Errors on other types. |
| `str(x)` | Converts any value to its display string (`nil` -> `"nil"`, booleans -> `"true"`/`"false"`, arrays/maps use bracket syntax). |
| `num(x)` | Converts a number or numeric string to a number. Errors on invalid strings and other types. |
| `push(array, value)` | Appends `value` to `array` and returns the same array. |
| `range(end)` / `range(start, end)` | New array of integers from `start` (default 0) to `end - 1`. Returns `[]` when `end <= start`. Result is capped at 1,000,000 elements. |
| `clock()` | Seconds since the Unix epoch as a number. |
| `keys(map)` | New array of the map's keys in insertion order. |

## Errors and limits

Compile errors show the line and column:

```text
mica: compile error at line 2, col 7: undefined variable "y"
```

Parse errors show what was expected:

```text
mica: parse error at line 2, col 1: expected ';' after expression, got end of input
```

Runtime errors include a stack trace:

```text
mica: runtime error: execution limit exceeded (1000 steps)
  at <main> (line 1)
```

Limits:

| Context | Steps | Call depth | Output | Wall time |
| --- | ---: | ---: | ---: | ---: |
| `mica run` (default) | 50,000,000 (override with `--max-steps`) | 256 | 1 MiB | none |
| `mica play` (`POST /api/run`) | 2,000,000 | 256 | 64 KiB | 2 s |

## Not supported

Classes/objects, modules or imports, exception handling, string indexing/slicing, string methods, default or variadic parameters, integer types, and tail-call optimisation. The grammar is deliberately small so the whole implementation stays readable.
