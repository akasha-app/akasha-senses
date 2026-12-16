#!/usr/bin/env perl
use strict;
use warnings;
use Digest::SHA;
use File::Spec;
use File::Temp qw(tempdir);

my $temporary = tempdir(CLEANUP => 1);
system($^X, 'scripts/package.pl', '0.0.0-ci', $temporary) == 0 or die "package check failed\n";
my @archives = glob "$temporary/*.tar.gz";
@archives == 1 or die "expected one platform archive\n";
my $archive = $archives[0];
open my $input, '<:raw', $archive or die "cannot read archive\n";
my $hash = Digest::SHA->new(256)->addfile($input)->hexdigest;
close $input;
open my $checksum, '<', "$archive.sha256" or die "missing checksum\n";
my $record = <$checksum>;
close $checksum;
index($record, "$hash  ") == 0 or die "checksum mismatch\n";
system('tar', '-xzf', $archive, '-C', $temporary) == 0 or die "cannot extract archive\n";
my @binaries = glob "$temporary/akasha-senses-*/akasha-senses";
@binaries == 1 or die "missing archived binary\n";
open my $process, '-|', $binaries[0], '--version' or die "cannot run extracted binary\n";
my $actual = do { local $/; <$process> };
close $process or die "extracted binary failed\n";
$actual eq "akasha-senses 0.0.0-ci\n" or die "archive version mismatch\n";
print "Package stamping, linkage, checksum and extraction passed.\n";
