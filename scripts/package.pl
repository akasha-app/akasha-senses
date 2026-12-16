#!/usr/bin/env perl
use strict;
use warnings;
use Digest::SHA;
use File::Copy qw(copy);
use File::Path qw(make_path);
use File::Spec;
use File::Temp qw(tempdir);
use POSIX qw(uname);

my ($version, $destination) = @ARGV;
defined $version && defined $destination && @ARGV == 2
    or die "usage: perl scripts/package.pl VERSION DIRECTORY\n";
$version =~ s/^v//;
$version =~ /\A\d+\.\d+\.\d+(?:-[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*)?\z/
    or die "invalid release version\n";
my ($system, undef, undef, undef, $machine) = uname();
my $os = $system eq 'Darwin' ? 'darwin' : $system eq 'Linux' ? 'linux' : die "unsupported platform\n";
my $arch = $machine eq 'arm64' || $machine eq 'aarch64' ? 'arm64' : $machine eq 'x86_64' ? 'amd64' : die "unsupported architecture\n";
$os ne 'darwin' || $arch eq 'arm64' or die "unsupported release platform\n";
for my $name (qw(SENSES_RELEASE_CC SENSES_RELEASE_CFLAGS SENSES_RELEASE_LDFLAGS SENSES_RELEASE_STATIC)) {
    exists $ENV{$name} or die "enter the Nix devShell before packaging\n";
}
my $temporary = tempdir(CLEANUP => 1);
my $name = "akasha-senses-$version-$os-$arch";
my $stage = File::Spec->catdir($temporary, $name);
make_path($stage, $destination);
my $binary = File::Spec->catfile($stage, 'akasha-senses');
{
    local %ENV = %ENV;
    $ENV{CC} = $ENV{SENSES_RELEASE_CC};
    $ENV{CGO_ENABLED} = '1';
    $ENV{CGO_CFLAGS} = $ENV{SENSES_RELEASE_CFLAGS};
    $ENV{CGO_LDFLAGS} = $ENV{SENSES_RELEASE_LDFLAGS};
    delete @ENV{grep { /^NIX_(?:CFLAGS|LDFLAGS)/ } keys %ENV};
    $ENV{GOWORK} = 'off';
    if ($os eq 'darwin') {
        delete @ENV{qw(SDKROOT DEVELOPER_DIR TOOLCHAINS)};
        open my $sdk_process, '-|', '/usr/bin/xcrun', '--sdk', 'macosx', '--show-sdk-path'
            or die "cannot find the system SDK\n";
        my $sdk = do { local $/; <$sdk_process> };
        close $sdk_process or die "system SDK lookup failed\n";
        chomp $sdk;
        $sdk ne '' && $sdk !~ /["\n\r]/ or die "invalid system SDK path\n";
        $ENV{SDKROOT} = $sdk;
        $ENV{MACOSX_DEPLOYMENT_TARGET} = '13.0';
        $ENV{CGO_CFLAGS} = "-isysroot \"$sdk\"";
        $ENV{CGO_LDFLAGS} = "-isysroot \"$sdk\" -lsqlite3";
    }
    my $flags = "-s -w -X github.com/akasha-app/akasha-senses/internal/app.Version=$version";
    $flags .= ' -linkmode external -extldflags -static' if $ENV{SENSES_RELEASE_STATIC} eq '1';
    system('go', 'build', '-trimpath', '-ldflags', $flags, '-o', $binary, '.') == 0
        or die "release build failed\n";
}
open my $process, '-|', $binary, '--version' or die "cannot run packaged binary: $!\n";
my $actual = do { local $/; <$process> };
close $process or die "packaged binary failed\n";
$actual eq "akasha-senses $version\n" or die "packaged version does not match release\n";
if ($os eq 'darwin') {
    open my $links, '-|', '/usr/bin/otool', '-L', $binary or die "cannot inspect linkage\n";
    my $libraries = do { local $/; <$links> };
    close $links or die "link inspection failed\n";
    $libraries !~ m{/nix/store/} or die "release depends on a Nix store path\n";
} else {
    open my $links, '-|', 'readelf', '-l', $binary or die "cannot inspect linkage\n";
    my $headers = do { local $/; <$links> };
    close $links or die "link inspection failed\n";
    $headers !~ /INTERP/ or die "Linux release is not static\n";
}
copy($_, File::Spec->catfile($stage, $_)) or die "cannot copy $_: $!\n" for qw(README.md LICENSE);
my $archive = File::Spec->rel2abs(File::Spec->catfile($destination, "$name.tar.gz"));
system('tar', '-czf', $archive, '-C', $temporary, $name) == 0 or die "cannot create archive\n";
open my $input, '<:raw', $archive or die "cannot read archive: $!\n";
my $hash = Digest::SHA->new(256)->addfile($input)->hexdigest;
close $input;
open my $checksum, '>', "$archive.sha256" or die "cannot write checksum: $!\n";
print {$checksum} "$hash  $name.tar.gz\n";
close $checksum or die "cannot close checksum: $!\n";
print "$archive\n";
