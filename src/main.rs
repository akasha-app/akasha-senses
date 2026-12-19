use akasha_senses::{cli, error::Error};
use std::io::Write;
use std::process::ExitCode;

fn main() -> ExitCode {
    let args: Vec<_> = std::env::args_os().skip(1).collect();
    let result = cli::run(&args).and_then(|output| {
        let mut stdout = std::io::stdout();
        stdout.write_all(output.as_bytes())?;
        stdout.flush()?;
        Ok::<_, Error>(())
    });
    match result {
        Ok(()) => ExitCode::SUCCESS,
        Err(error) => {
            // A caller that closed stdout learns of the failure from the status.
            let _ = writeln!(std::io::stdout(), "{}", error.to_json());
            ExitCode::FAILURE
        }
    }
}
