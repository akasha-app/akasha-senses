use crate::error::{Error, Result};
use std::ffi::{OsStr, OsString};
use std::os::unix::ffi::{OsStrExt, OsStringExt};

pub enum Flag<'a> {
    Text(&'a mut OsString),
    Integer(&'a mut i64),
    Switch(&'a mut bool),
}

/// Reads options up to the first operand and returns the operands. An option
/// is spelled `--name value`, `--name=value` or with a single dash.
pub fn parse<'a>(args: &'a [OsString], flags: &mut [(&str, Flag)]) -> Result<&'a [OsString]> {
    let mut rest = args;
    while let [arg, after @ ..] = rest {
        let arg = arg.as_bytes();
        if arg == b"--" {
            return Ok(after);
        }
        let Some(option) = arg.strip_prefix(b"-").filter(|option| !option.is_empty()) else {
            break;
        };
        rest = after;
        let option = option.strip_prefix(b"-").unwrap_or(option);
        let (name, inline) = match option.iter().position(|&b| b == b'=') {
            Some(at) => (&option[..at], Some(&option[at + 1..])),
            None => (option, None),
        };
        let (_, flag) = flags
            .iter_mut()
            .find(|(known, _)| known.as_bytes() == name)
            .ok_or(Error::Usage)?;
        if let Flag::Switch(on) = flag {
            **on = inline.map_or(Ok(true), boolean)?;
            continue;
        }
        let value = match (inline, rest) {
            (Some(value), _) => value,
            (None, [value, after @ ..]) => {
                rest = after;
                value.as_bytes()
            }
            (None, []) => return Err(Error::Usage),
        };
        match flag {
            Flag::Text(text) => **text = OsString::from_vec(value.to_vec()),
            Flag::Integer(number) => **number = integer(OsStr::from_bytes(value))?,
            Flag::Switch(_) => unreachable!("switches take no separate value"),
        }
    }
    Ok(rest)
}

pub fn integer(text: &OsStr) -> Result<i64> {
    text.to_str()
        .and_then(|text| text.parse().ok())
        .ok_or(Error::Usage)
}

fn boolean(text: &[u8]) -> Result<bool> {
    match text {
        b"1" | b"t" | b"T" | b"true" | b"TRUE" | b"True" => Ok(true),
        b"0" | b"f" | b"F" | b"false" | b"FALSE" | b"False" => Ok(false),
        _ => Err(Error::Usage),
    }
}
