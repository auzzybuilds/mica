"use strict";

const EXAMPLES = {
  welcome: {
    label: "Welcome tour",
    code: `// Welcome to mica, a small scripting language with a bytecode VM.
// Edit this code, pick another example, or press Ctrl+Enter to run.

fn fib(n) {
  if (n < 2) { return n; }
  return fib(n - 1) + fib(n - 2);
}

let nums = [];
for (let i = 0; i < 10; i = i + 1) {
  push(nums, fib(i));
}
print("first 10 fibonacci numbers:", nums);

let makeAdder = fn(a) {
  return fn(b) { return a + b; };
};
let addTen = makeAdder(10);
print("addTen(5) =", addTen(5));

let scores = {"alice": 42, "bob": 17, "carol": 31};
for (let name in keys(scores)) {
  print(name + " scored " + str(scores[name]));
}
`,
  },
  fib: {
    label: "Recursive Fibonacci",
    code: `// Recursive Fibonacci: the classic VM benchmark example.
fn fib(n) {
  if (n < 2) { return n; }
  return fib(n - 1) + fib(n - 2);
}

for (let i = 0; i <= 10; i = i + 1) {
  print("fib(" + str(i) + ") = " + str(fib(i)));
}
`,
  },
  fizzbuzz: {
    label: "FizzBuzz",
    code: `// FizzBuzz in a single expression-building pass.
fn fizzbuzz(n) {
  let out = "";
  for (let i = 1; i <= n; i = i + 1) {
    if (i % 15 == 0) {
      out = out + "FizzBuzz";
    } else if (i % 3 == 0) {
      out = out + "Fizz";
    } else if (i % 5 == 0) {
      out = out + "Buzz";
    } else {
      out = out + str(i);
    }
    if (i < n) { out = out + " "; }
  }
  return out;
}

print(fizzbuzz(15));
`,
  },
  closures: {
    label: "Closures",
    code: `// Closures capture variables by reference and outlive their outer call.
fn makeCounter(start) {
  let count = start;
  return fn() {
    count = count + 1;
    return count;
  };
}

fn add(a) {
  return fn(b) { return a + b; };
}

fn compose(f, g) {
  return fn(x) { return f(g(x)); };
}

let counter = makeCounter(10);
print(counter(), counter(), counter());

let addTen = add(10);
print(addTen(5), compose(addTen, addTen)(1));

let addThenDouble = compose(fn(x) { return x * 2; }, add(5));
print(addThenDouble(3));
`,
  },
  quicksort: {
    label: "Quicksort",
    code: `// Quicksort over arrays with a three-way partition.
fn concat(a, b) {
  let out = [];
  for (let x in a) { push(out, x); }
  for (let x in b) { push(out, x); }
  return out;
}

fn quicksort(items) {
  if (len(items) <= 1) { return items; }
  let pivot = items[0];
  let less = [];
  let equal = [];
  let more = [];
  for (let x in items) {
    if (x < pivot) {
      push(less, x);
    } else if (x == pivot) {
      push(equal, x);
    } else {
      push(more, x);
    }
  }
  return concat(concat(quicksort(less), equal), quicksort(more));
}

print(quicksort([5, 3, 8, 4, 2, 7, 1, 10, 9, 6, 3]));
print(quicksort(["pear", "apple", "orange"]));
`,
  },
  wordcount: {
    label: "Word count",
    code: `// Word frequency count with maps, string iteration and insertion sort.
let text = "the quick brown fox jumps over the lazy dog the fox";

fn splitWords(s) {
  let words = [];
  let current = "";
  for (let ch in s) {
    if (ch == " ") {
      if (len(current) > 0) {
        push(words, current);
        current = "";
      }
    } else {
      current = current + ch;
    }
  }
  if (len(current) > 0) { push(words, current); }
  return words;
}

fn sortStrings(items) {
  let out = [];
  for (let x in items) {
    let placed = false;
    let next = [];
    for (let y in out) {
      if (!placed && x < y) {
        push(next, x);
        placed = true;
      }
      push(next, y);
    }
    if (!placed) { push(next, x); }
    out = next;
  }
  return out;
}

let counts = {};
for (let word in splitWords(text)) {
  if (counts[word] == nil) {
    counts[word] = 1;
  } else {
    counts[word] = counts[word] + 1;
  }
}

for (let word in sortStrings(keys(counts))) {
  print(word + ": " + str(counts[word]));
}
`,
  },
  errors: {
    label: "Errors and stack traces",
    code: `// Runtime errors include a line number and a stack trace.
fn divide(a, b) {
  return a / b;
}

fn average(values) {
  let total = 0;
  for (let v in values) { total = total + v; }
  return divide(total, len(values));
}

print("average:", average([4, 8, 15]));
print("now divide by zero:");
print(average([]));
`,
  },
};

const codeEl = document.getElementById("code");
const gutterEl = document.getElementById("gutter");
const outputEl = document.getElementById("output");
const statusEl = document.getElementById("status");
const statusTextEl = document.getElementById("status-text");
const stepsEl = document.getElementById("steps");
const timeEl = document.getElementById("time");
const runBtn = document.getElementById("run");
const clearBtn = document.getElementById("clear");
const examplesEl = document.getElementById("examples");

let running = false;

function loadExample(name) {
  const example = EXAMPLES[name] || EXAMPLES.welcome;
  codeEl.value = example.code;
  updateGutter();
  clearOutput("Press Run or Ctrl+Enter to execute main.mica.");
  setStatus("idle", "Ready");
  stepsEl.textContent = "0";
  timeEl.textContent = "0 ms";
}

function populateExamples() {
  Object.keys(EXAMPLES).forEach((key) => {
    const opt = document.createElement("option");
    opt.value = key;
    opt.textContent = EXAMPLES[key].label;
    examplesEl.appendChild(opt);
  });
}

function updateGutter() {
  const lines = codeEl.value.split("\n").length;
  let text = "";
  for (let i = 1; i <= lines; i++) {
    text += i + "\n";
  }
  gutterEl.textContent = text.replace(/\n$/, "");
  gutterEl.scrollTop = codeEl.scrollTop;
}

function setStatus(state, text) {
  statusEl.dataset.state = state;
  statusTextEl.textContent = text;
}

function clearOutput(message) {
  outputEl.textContent = "";
  if (message) {
    const hint = document.createElement("span");
    hint.className = "hint";
    hint.textContent = message;
    outputEl.appendChild(hint);
  }
}

function appendLine(text, className) {
  const el = document.createElement(className ? "span" : "span");
  if (className) {
    el.className = className;
  }
  el.textContent = text;
  outputEl.appendChild(el);
}

function renderResult(res) {
  outputEl.textContent = "";
  const prompt = document.createElement("span");
  prompt.className = "prompt";
  prompt.textContent = "$ mica run main.mica\n";
  outputEl.appendChild(prompt);

  if (res.output) {
    outputEl.appendChild(document.createTextNode(res.output));
    if (!res.output.endsWith("\n")) {
      outputEl.appendChild(document.createTextNode("\n"));
    }
  } else if (res.ok) {
    appendLine("(no output — use print(...) to show values)\n", "dim");
  }

  if (!res.ok) {
    if (res.error) {
      appendLine(res.error + (res.error.endsWith("\n") ? "" : "\n"), "err");
    } else {
      appendLine("execution failed\n", "err");
    }
  }
  outputEl.scrollTop = 0;
}

async function runCode() {
  if (running) {
    return;
  }
  running = true;
  runBtn.disabled = true;
  setStatus("running", "Running…");
  clearOutput("");
  const prompt = document.createElement("span");
  prompt.className = "prompt";
  prompt.textContent = "$ mica run main.mica\n";
  outputEl.appendChild(prompt);
  const pending = document.createElement("span");
  pending.className = "dim";
  pending.textContent = "running…";
  outputEl.appendChild(pending);

  try {
    const response = await fetch("/api/run", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ code: codeEl.value }),
    });
    let data;
    try {
      data = await response.json();
    } catch (parseErr) {
      data = { ok: false, output: "", error: "server returned HTTP " + response.status, steps: 0, duration_ms: 0 };
    }
    if (!response.ok && !data.error) {
      data.ok = false;
      data.error = "server returned HTTP " + response.status;
    }
    renderResult(data);
    stepsEl.textContent = Number(data.steps || 0).toLocaleString("en-US");
    timeEl.textContent = Number(data.duration_ms || 0).toFixed(2) + " ms";
    if (data.ok) {
      setStatus("ok", "OK");
    } else {
      const isLimit = /limit exceeded|timed out/.test(data.error || "");
      setStatus("error", isLimit ? "Limit reached" : "Error");
    }
  } catch (err) {
    renderResult({ ok: false, output: "", error: "network error: could not reach the playground server" });
    setStatus("error", "Network error");
  } finally {
    running = false;
    runBtn.disabled = false;
    codeEl.focus();
  }
}

function insertText(before, after) {
  const start = codeEl.selectionStart;
  const end = codeEl.selectionEnd;
  const value = codeEl.value;
  codeEl.value = value.slice(0, start) + before + value.slice(end) + after;
  const caret = start + before.length;
  codeEl.selectionStart = caret;
  codeEl.selectionEnd = caret;
  updateGutter();
}

codeEl.addEventListener("input", updateGutter);
codeEl.addEventListener("scroll", () => {
  gutterEl.scrollTop = codeEl.scrollTop;
});

codeEl.addEventListener("keydown", (event) => {
  if (event.key === "Tab") {
    event.preventDefault();
    insertText("  ", "");
    return;
  }
  if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
    event.preventDefault();
    runCode();
    return;
  }
  if (event.key === "Enter" && !event.shiftKey) {
    const start = codeEl.selectionStart;
    const before = codeEl.value.slice(0, start);
    const currentLine = before.slice(before.lastIndexOf("\n") + 1);
    const indentMatch = currentLine.match(/^[ \t]*/);
    let indent = indentMatch ? indentMatch[0] : "";
    if (/[{(\[]\s*$/.test(currentLine)) {
      indent += "  ";
    }
    if (indent.length > 0) {
      event.preventDefault();
      insertText("\n" + indent, "");
    }
  }
});

runBtn.addEventListener("click", runCode);
clearBtn.addEventListener("click", () => {
  clearOutput("Editor cleared. Press Run or Ctrl+Enter to execute.");
  setStatus("idle", "Ready");
  stepsEl.textContent = "0";
  timeEl.textContent = "0 ms";
  codeEl.value = "";
  updateGutter();
  codeEl.focus();
});

examplesEl.addEventListener("change", () => {
  loadExample(examplesEl.value);
  codeEl.focus();
});

populateExamples();
examplesEl.value = "welcome";
loadExample("welcome");
