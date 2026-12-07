//! cmdline.rs -- build a Windows command line from a program and its arguments.
//!
//! Purpose: MXC (windows.rs) takes one command-line string, which Windows splits again with the
//! `CommandLineToArgvW` / MSVC C runtime rules. This file quotes each argument so it comes back
//! exactly as the job sent it. No Windows code here, so the tests run on every platform.
//!
//! Security: CWE-88 (argument injection): spaces, tabs and quotes cannot split or merge
//! arguments. `.bat`/`.cmd` (re-parsed by cmd.exe) are refused earlier in contract.rs (CWE-78).
//! Dependencies: none.

#![cfg_attr(not(windows), allow(dead_code))]

/// Quotes one argument for a Windows command line so `CommandLineToArgvW` (and the MSVC C
/// runtime) give it back unchanged: backslashes are doubled only before a quote or the end.
///
/// Security: prevents argument splitting or injection through spaces and quotes (CWE-88).
pub fn quote_arg(a: &str, out: &mut String) {
    let needs = a.is_empty()
        || a.chars()
            .any(|c| matches!(c, ' ' | '\t' | '\n' | '\x0b' | '"'));
    if !needs {
        out.push_str(a);
        return;
    }
    out.push('"');
    let mut backslashes = 0usize;
    for c in a.chars() {
        match c {
            '\\' => backslashes += 1,
            '"' => {
                out.extend(std::iter::repeat_n('\\', backslashes * 2 + 1));
                out.push('"');
                backslashes = 0;
            }
            _ => {
                out.extend(std::iter::repeat_n('\\', backslashes));
                backslashes = 0;
                out.push(c);
            }
        }
    }
    out.extend(std::iter::repeat_n('\\', backslashes * 2));
    out.push('"');
}

/// The full command line: the program (always quoted; contract.rs already refused quotes in
/// paths) followed by each argument quoted with [`quote_arg`].
pub fn command_line(program: &str, args: &[String]) -> String {
    let mut s =
        String::with_capacity(program.len() + 2 + args.iter().map(|a| a.len() + 3).sum::<usize>());
    s.push('"');
    s.push_str(program);
    s.push('"');
    for a in args {
        s.push(' ');
        quote_arg(a, &mut s);
    }
    s
}

#[cfg(test)]
mod tests {
    use super::*;

    /// Reference splitter: the documented CommandLineToArgvW rules for arguments after argv[0].
    fn split(s: &str) -> Vec<String> {
        let mut out = Vec::new();
        let c: Vec<char> = s.chars().collect();
        let mut i = 0;
        while i < c.len() {
            while i < c.len() && (c[i] == ' ' || c[i] == '\t') {
                i += 1;
            }
            if i >= c.len() {
                break;
            }
            let mut cur = String::new();
            let mut inq = false;
            while i < c.len() && (inq || (c[i] != ' ' && c[i] != '\t')) {
                let mut bs = 0;
                while i < c.len() && c[i] == '\\' {
                    bs += 1;
                    i += 1;
                }
                if i < c.len() && c[i] == '"' {
                    cur.extend(std::iter::repeat_n('\\', bs / 2));
                    if bs % 2 == 1 {
                        cur.push('"');
                    } else {
                        inq = !inq;
                    }
                    i += 1;
                } else {
                    cur.extend(std::iter::repeat_n('\\', bs));
                    if i < c.len() && (inq || (c[i] != ' ' && c[i] != '\t')) {
                        cur.push(c[i]);
                        i += 1;
                    }
                }
            }
            out.push(cur);
        }
        out
    }

    #[test]
    fn arguments_round_trip() {
        let cases: Vec<Vec<String>> = vec![
            vec!["plain".into(), "".into(), "two words".into()],
            vec![
                "a\"b".into(),
                "c:\\dir\\".into(),
                "c:\\dir with space\\".into(),
            ],
            vec![
                "\\\\\"".into(),
                "\t".into(),
                "x & del y".into(),
                "%PATH%".into(),
            ],
            vec!["--flag=\"quoted value\"".into(), "trailing\\\\".into()],
        ];
        for args in cases {
            let line = command_line(r"C:\Program Files\x.exe", &args);
            let mut got = split(&line);
            assert_eq!(got.remove(0), r"C:\Program Files\x.exe");
            assert_eq!(got, args, "line was {line}");
        }
    }

    #[test]
    fn simple_arguments_stay_unquoted() {
        assert_eq!(
            command_line(r"C:\a.exe", &["-c".into(), "print(1)".into()]),
            r#""C:\a.exe" -c print(1)"#
        );
    }
}
