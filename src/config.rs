use crate::error::{Error, Result};
use crate::{json, paths};
use serde::{Deserialize, Serialize};
use serde_json::value::RawValue;
use std::collections::HashSet;
use std::path::Path;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Kind {
    Claude,
    Codex,
    Markdown,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum EntryType {
    Message,
    ToolCall,
    ToolResult,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Config {
    pub sources: Vec<Source>,
    pub exclude: Exclude,
    pub retention_days: i64,
    pub max_text_bytes: i64,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Source {
    pub id: String,
    pub kind: Kind,
    pub root: String,
    pub entries: Vec<EntryType>,
    pub backfill: bool,
}

/// An absent list is kept apart from an empty one, because the fingerprint
/// stored with each change tells them apart.
#[derive(Debug, Clone, Default, PartialEq, Serialize)]
pub struct Exclude {
    pub paths: Option<Vec<String>>,
    pub text: Option<Vec<String>>,
    pub tools: Option<Vec<String>>,
}

impl Config {
    pub fn parse(data: &[u8]) -> Result<Self> {
        parse(data).map_err(|_| Error::InvalidConfig)
    }
}

impl Source {
    /// Identifies what a source reads; a different scope starts the source
    /// over.
    pub fn scope(&self) -> Result<String> {
        json::to_string(&(self.kind, &self.root))
    }

    pub fn root(&self) -> &Path {
        Path::new(&self.root)
    }
}

impl Exclude {
    pub fn paths(&self) -> impl Iterator<Item = &Path> {
        self.paths.iter().flatten().map(Path::new)
    }

    pub fn covers_text(&self, text: &str) -> bool {
        self.text.iter().flatten().any(|t| text.contains(t))
    }

    pub fn covers_tool(&self, name: &str) -> bool {
        self.tools.iter().flatten().any(|t| t == name)
    }

    pub fn has_tools(&self) -> bool {
        self.tools.iter().flatten().next().is_some()
    }
}

fn parse(data: &[u8]) -> Result<Config> {
    let mut version = 0;
    let mut sources = None;
    let mut config = Config {
        sources: Vec::new(),
        exclude: Exclude::default(),
        retention_days: 14,
        max_text_bytes: 65_536,
    };
    let data = json::lossy(data);
    for (key, value) in json::members(&data)? {
        let names = [
            "version",
            "sources",
            "exclude",
            "retention_days",
            "max_text_bytes",
        ];
        match json::name(&key, &names) {
            Some("version") => json::assign(value, &mut version)?,
            Some("sources") => sources = json::elements(value.get())?,
            Some("exclude") => parse_exclude(value, &mut config.exclude)?,
            Some("retention_days") => json::assign(value, &mut config.retention_days)?,
            Some("max_text_bytes") => json::assign(value, &mut config.max_text_bytes)?,
            _ => return Err(Error::InvalidConfig),
        }
    }
    require(version == 1)?;
    require(config.retention_days > 0 && config.max_text_bytes > 0)?;
    for path in config.exclude.paths.iter_mut().flatten() {
        *path = absolute(path)?;
    }
    require(!config.exclude.text.iter().flatten().any(String::is_empty))?;
    config.sources = sources
        .unwrap_or_default()
        .into_iter()
        .map(parse_source)
        .collect::<Result<_>>()?;
    require(!config.sources.is_empty())?;
    let mut seen = HashSet::new();
    require(config.sources.iter().all(|source| seen.insert(&source.id)))?;
    Ok(config)
}

fn parse_exclude(value: &RawValue, exclude: &mut Exclude) -> Result<()> {
    for (key, value) in json::members(value.get())? {
        match json::name(&key, &["paths", "text", "tools"]) {
            Some("paths") => exclude.paths = texts(value)?,
            Some("text") => exclude.text = texts(value)?,
            Some("tools") => exclude.tools = texts(value)?,
            _ => return Err(Error::InvalidConfig),
        }
    }
    Ok(())
}

fn parse_source(value: &RawValue) -> Result<Source> {
    let (mut id, mut kind, mut root) = (String::new(), String::new(), String::new());
    let mut entries = None;
    let mut backfill = false;
    for (key, value) in json::members(value.get())? {
        match json::name(&key, &["id", "kind", "root", "entries", "backfill"]) {
            Some("id") => json::assign_text(value, &mut id)?,
            Some("kind") => json::assign_text(value, &mut kind)?,
            Some("root") => json::assign_text(value, &mut root)?,
            Some("entries") => entries = texts(value)?,
            Some("backfill") => json::assign(value, &mut backfill)?,
            _ => return Err(Error::InvalidConfig),
        }
    }
    require(is_name(&id))?;
    let kind = match kind.as_str() {
        "claude" => Kind::Claude,
        "codex" => Kind::Codex,
        "markdown" => Kind::Markdown,
        _ => return Err(Error::InvalidConfig),
    };
    let entries = match (kind, entries) {
        (Kind::Markdown, None) => Vec::new(),
        (Kind::Markdown, Some(_)) => return Err(Error::InvalidConfig),
        (_, None) => vec![EntryType::Message],
        (_, Some(entries)) => entries
            .iter()
            .map(|entry| match entry.as_str() {
                "message" => Ok(EntryType::Message),
                "tool_call" => Ok(EntryType::ToolCall),
                "tool_result" => Ok(EntryType::ToolResult),
                _ => Err(Error::InvalidConfig),
            })
            .collect::<Result<_>>()?,
    };
    Ok(Source {
        id,
        kind,
        root: absolute(&root)?,
        entries,
        backfill,
    })
}

fn texts(value: &RawValue) -> Result<Option<Vec<String>>> {
    json::elements(value.get())?
        .map(|elements| elements.iter().map(|e| json::text(e.get())).collect())
        .transpose()
}

fn absolute(path: &str) -> Result<String> {
    require(path.starts_with('/'))?;
    let cleaned = paths::clean(Path::new(path));
    Ok(json::lossy(paths::bytes(&cleaned)).into_owned())
}

fn require(condition: bool) -> Result<()> {
    condition.then_some(()).ok_or(Error::InvalidConfig)
}

/// Sources and consumers are named with lowercase letters, digits and `-`.
pub(crate) fn is_name(name: &str) -> bool {
    !name.is_empty()
        && !name.starts_with('-')
        && name
            .bytes()
            .all(|b| matches!(b, b'a'..=b'z' | b'0'..=b'9' | b'-'))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn parse(json: &str) -> Result<Config> {
        Config::parse(json.as_bytes())
    }

    #[test]
    fn defaults_are_filled_in() {
        let config =
            parse(r#"{"version":1,"sources":[{"id":"claude","kind":"claude","root":"/logs/"}]}"#)
                .unwrap();
        assert_eq!(
            config,
            Config {
                sources: vec![Source {
                    id: "claude".into(),
                    kind: Kind::Claude,
                    root: "/logs".into(),
                    entries: vec![EntryType::Message],
                    backfill: false,
                }],
                exclude: Exclude::default(),
                retention_days: 14,
                max_text_bytes: 65_536,
            }
        );
    }

    #[test]
    fn keys_match_in_any_letter_case_and_null_means_the_default() {
        let config = parse(
            r#"{"Version":1,"SOURCES":[{"ID":"a","kind":"codex","root":"/a","entries":null}],
                "exclude":null,"retention_days":null}"#,
        )
        .unwrap();
        assert_eq!(config.sources[0].entries, [EntryType::Message]);
        assert_eq!(config.retention_days, 14);
    }

    #[test]
    fn invalid_configurations_are_rejected() {
        const SOURCE: &str = r#"{"id":"a","kind":"markdown","root":"/a"}"#;
        let with = |rest: &str| format!(r#"{{"version":1,"sources":[{SOURCE}]{rest}}}"#);
        let only = |source: &str| format!(r#"{{"version":1,"sources":[{source}]}}"#);
        assert!(parse(&with("")).is_ok());
        for json in [
            String::new(),
            "null".into(),
            "[]".into(),
            with(r#","extra":1"#),
            with("").replace(r#""version":1"#, r#""version":2"#),
            with("").replace(r#""version":1"#, r#""version":1.0"#),
            with("").replace(r#""version":1"#, r#""version":"1""#),
            only(""),
            only("null"),
            only(&format!("{SOURCE},{SOURCE}")),
            only(r#"{"id":"a","kind":"markdown","root":"a"}"#),
            only(r#"{"id":"A","kind":"markdown","root":"/a"}"#),
            only(r#"{"id":"","kind":"markdown","root":"/a"}"#),
            only(r#"{"id":"a","kind":"slack","root":"/a"}"#),
            only(r#"{"id":"a","kind":"command"}"#),
            only(r#"{"id":"a","kind":"codex","root":"/a","entries":["thinking"]}"#),
            only(r#"{"id":"a","kind":"markdown","root":"/a","entries":["message"]}"#),
            only(r#"{"id":"a","kind":"markdown","root":"/a","entries":[]}"#),
            only(r#"{"id":"a","kind":"markdown","root":"/a","window":true}"#),
            only(r#"{"id":"a","kind":"markdown","root":"/a","backfill":1}"#),
            with(r#","exclude":{"paths":["x"]}"#),
            with(r#","exclude":{"text":[""]}"#),
            with(r#","exclude":{"names":[]}"#),
            with(r#","retention_days":0"#),
            with(r#","retention_days":9223372036854775808"#),
            with(r#","max_text_bytes":0"#),
            with("") + "}",
        ] {
            assert_eq!(parse(&json), Err(Error::InvalidConfig), "{json}");
        }
    }

    #[test]
    fn a_path_exclusion_ignores_a_trailing_separator() {
        let config = parse(
            r#"{"version":1,"sources":[{"id":"notes","kind":"markdown","root":"/studio"}],"exclude":{"paths":["/studio/private/"]}}"#,
        )
        .unwrap();
        assert_eq!(config.exclude.paths.unwrap(), ["/studio/private"]);
    }

    #[test]
    fn scope_is_written_as_stored_by_earlier_versions() {
        let source = Source {
            id: "a".into(),
            kind: Kind::Markdown,
            root: "/R&D <1>".into(),
            entries: Vec::new(),
            backfill: true,
        };
        assert_eq!(
            source.scope().unwrap(),
            r#"["markdown","/R\u0026D \u003c1\u003e"]"#
        );
    }
}
