#!/usr/bin/env perl
use strict;
use warnings;
use File::Basename qw(dirname);
use File::Find;
use File::Spec;
use JSON::PP qw(decode_json);

my @files = qw(README.md AGENTS.md CONTRIBUTING.md evaluation/README.md);
find(sub { push @files, $File::Find::name if -f $_ && /\.md\z/ }, 'docs');
my @errors;
for my $file (@files) {
    open my $input, '<:raw', $file or die "cannot read $file: $!\n";
    my $text = do { local $/; <$input> };
    close $input;
    while ($text =~ /\]\(([^)]+)\)/g) {
        my $link = $1;
        next if $link =~ /\A(?:[a-z][a-z0-9+.-]*:|#)/i;
        $link =~ s/#.*\z//;
        next if $link eq '';
        my $target = File::Spec->catfile(dirname($file), $link);
        push @errors, "$file: missing link $link" unless -e $target;
    }
    while ($text =~ /```json\s*\n(.*?)\n```/sg) {
        eval { decode_json($1); 1 } or push @errors, "$file: invalid JSON example";
    }
}
die join("\n", @errors) . "\n" if @errors;
print "Documentation links and JSON examples passed (" . scalar(@files) . " files).\n";
