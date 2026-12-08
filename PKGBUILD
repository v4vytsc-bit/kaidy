# Maintainer: Wraient <rushikeshwastaken@gmail.com>
pkgname='kaidy'
pkgver=1.1.4
pkgrel=1
pkgdesc="Watch anime in CLI with AniList Tracking, Discord RPC, Intro/Outro/Filler/Recap Skipping, etc."
arch=('x86_64')
url="https://github.com/v4vytsc-bit/kaidy"
license=('GPL')
depends=('mpv' 'rofi' 'ueberzugpp')
provides=('kaidy')
conflicts=('kaidy')
source=("https://github.com/v4vytsc-bit/kaidy/releases/download/v${pkgver}/kaidy-linux-x86_64")
sha256sums=('SKIP')

package() {
  install -Dm755 "$srcdir/kaidy-linux-x86_64" "$pkgdir/usr/bin/kaidy"
}
