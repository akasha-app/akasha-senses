use crate::config::{Config, is_name};
use crate::error::{Error, Result};
use crate::feed::{Engine, SourceError, SourceResult, stop_asking};
use crate::flags::{self, Flag};
use crate::store::Store;
use crate::watch::Watch;
use crate::{data_root, json, paths, skills, time};
use serde::Serialize;
use std::ffi::{OsStr, OsString};
use std::fs;
use std::io::{self, ErrorKind, Write};
use std::path::{Path, PathBuf};
use std::{process, thread};

const UNKNOWN_COMMAND: Error =
    Error::Malformed("The command is one of changes, ack, sync, status, watch and install skills.");
const UNEXPECTED_ARGUMENT: Error = Error::Malformed("The command takes options only.");
const INSTALL: Error = Error::Malformed("The form is `install skills DIR`.");

/// Returns what the command prints.
pub fn run(args: &[OsString]) -> Result<String> {
    let [command, args @ ..] = args else {
        return Err(UNKNOWN_COMMAND);
    };
    match command.to_str() {
        Some("--version") if args.is_empty() => {
            Ok(concat!("akasha-senses ", env!("CARGO_PKG_VERSION"), "\n").into())
        }
        Some("changes") => changes(args),
        Some("ack") => ack(args),
        Some("sync") => sync(args),
        Some("status") => status(args),
        Some("watch") => watch(args),
        Some("install") => install(args),
        _ => Err(UNKNOWN_COMMAND),
    }
}

fn changes(args: &[OsString]) -> Result<String> {
    let mut config = OsString::new();
    let mut consumer = OsString::from("default");
    let mut limit = 100;
    let mut no_sync = false;
    let operands = flags::parse(
        args,
        &mut [
            ("config", Flag::Text(&mut config)),
            ("consumer", Flag::Text(&mut consumer)),
            ("limit", Flag::Integer(&mut limit)),
            ("no-sync", Flag::Switch(&mut no_sync)),
        ],
    )?;
    if !operands.is_empty() {
        return Err(UNEXPECTED_ARGUMENT);
    }
    if limit < 1 {
        return Err(Error::Malformed("The limit must be at least 1."));
    }
    let mut engine = open(&config)?;
    let results = if no_sync {
        Vec::new()
    } else {
        engine.sync_latest(&|| load(&config))?
    };
    let mut page = engine.changes(&consumer.to_string_lossy(), limit)?;
    page.errors = results
        .into_iter()
        .filter_map(|SourceResult { source, error, .. }| {
            error.map(|error| SourceError { source, error })
        })
        .collect();
    object(&page)
}

fn ack(args: &[OsString]) -> Result<String> {
    #[derive(Serialize)]
    struct Acknowledged<'a> {
        acked: i64,
        consumer: &'a str,
    }

    let mut config = OsString::new();
    let mut consumer = OsString::from("default");
    let operands = flags::parse(
        args,
        &mut [
            ("config", Flag::Text(&mut config)),
            ("consumer", Flag::Text(&mut consumer)),
        ],
    )?;
    let [seq] = operands else {
        return Err(Error::Malformed(
            "One sequence is expected, after the options.",
        ));
    };
    let seq = flags::integer(seq)?;
    let consumer = &consumer.to_string_lossy();
    let acked = open(&config)?.ack(consumer, seq)?;
    object(&Acknowledged { acked, consumer })
}

fn sync(args: &[OsString]) -> Result<String> {
    #[derive(Serialize)]
    struct Synced {
        sources: Vec<SourceResult>,
    }

    let config = only_config(args)?;
    let sources = open(&config)?.sync_latest(&|| load(&config))?;
    object(&Synced { sources })
}

fn status(args: &[OsString]) -> Result<String> {
    object(&open(&only_config(args)?)?.status()?)
}

/// Never returns what to print, because it prints each signal when it comes.
fn watch(args: &[OsString]) -> Result<String> {
    #[derive(Serialize)]
    struct Signalled<'a> {
        signal: Signal<'a>,
    }
    #[derive(Serialize)]
    struct Signal<'a> {
        source: &'a str,
        urgent: bool,
    }

    let mut config = OsString::new();
    let mut consumer = OsString::from("default");
    let operands = flags::parse(
        args,
        &mut [
            ("config", Flag::Text(&mut config)),
            ("consumer", Flag::Text(&mut consumer)),
        ],
    )?;
    if !operands.is_empty() {
        return Err(UNEXPECTED_ARGUMENT);
    }
    let consumer = consumer.to_string_lossy();
    let engine = open(&config)?;
    // Before stdin can end the program, which would hide the mistake.
    if !is_name(&consumer) {
        return Err(Error::InvalidConsumer);
    }
    end_with_stdin();
    Watch {
        engine,
        consumer: &consumer,
        own: paths::resolve(&data_root::from_env()?)?.join("senses"),
        load: &|| load(&config),
        signal: &mut |source, urgent| {
            let line = object(&Signalled {
                signal: Signal { source, urgent },
            })?;
            let mut stdout = io::stdout().lock();
            stdout.write_all(line.as_bytes())?;
            Ok(stdout.flush()?)
        },
    }
    .run()
    .map(|never| match never {})
}

/// Ends the program when stdin closes, which also happens when whoever started
/// it dies. Every change is recorded as a whole before it is signalled, so
/// nothing has to be finished first.
fn end_with_stdin() {
    thread::spawn(|| {
        let _ = io::copy(&mut io::stdin().lock(), &mut io::sink());
        stop_asking();
        process::exit(0);
    });
}

fn install(args: &[OsString]) -> Result<String> {
    #[derive(Serialize)]
    struct Installed {
        installed: Vec<String>,
    }

    let [what, dir] = args else {
        return Err(INSTALL);
    };
    if what != "skills" {
        return Err(INSTALL);
    }
    let installed = skills::install(Path::new(dir))?
        .iter()
        .map(|path| json::lossy(paths::bytes(path)).into_owned())
        .collect();
    object(&Installed { installed })
}

fn only_config(args: &[OsString]) -> Result<OsString> {
    let mut config = OsString::new();
    let operands = flags::parse(args, &mut [("config", Flag::Text(&mut config))])?;
    operands
        .is_empty()
        .then_some(config)
        .ok_or(UNEXPECTED_ARGUMENT)
}

fn open(config: &OsStr) -> Result<Engine> {
    Ok(Engine {
        config: load(config)?,
        store: Store::open(&data_root::from_env()?)?,
        now: Box::new(time::now),
    })
}

fn load(config: &OsStr) -> Result<Config> {
    let root = data_root::from_env()?;
    let config = if config.is_empty() {
        paths::join(&root, "senses/sources.json")
    } else {
        PathBuf::from(config)
    };
    let config = fs::read(config).map_err(|error| match error.kind() {
        ErrorKind::NotFound => Error::Configuration("There is no source configuration."),
        _ => Error::Configuration("The source configuration cannot be read."),
    })?;
    Config::parse(&config)
}

fn object(value: &impl Serialize) -> Result<String> {
    Ok(json::to_string(value)? + "\n")
}
