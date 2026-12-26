# Maintainer: v4vytsc-bit <v4vytsc-bit@users.noreply.github.com>
pkgname='kaidy'
pkgver=1.1.22
pkgrel=1
pkgdesc="Watch anime in the terminal with AniList/MAL tracking, downloads, and Discord RPC"
arch=('x86_64')
url="https://github.com/v4vytsc-bit/kaidy"
license=('GPL')
depends=('mpv')
optdepends=('ffmpeg: lossless MP4 remuxing for HLS downloads' 'rofi: Rofi launcher mode')
provides=('kaidy')
conflicts=('kaidy')
source=("https://github.com/v4vytsc-bit/kaidy/releases/download/v${pkgver}/kaidy-linux-x86_64")
sha256sums=('SKIP')

package() {
  install -Dm755 "$srcdir/kaidy-linux-x86_64" "$pkgdir/usr/bin/kaidy"
}
