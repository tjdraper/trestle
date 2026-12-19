#include "Pairing/QRCode.h"

#include <QPainter>

#include <BitMatrix.h>
#include <MultiFormatWriter.h>
#include <ReadBarcode.h>
#include <algorithm>
#include <stdexcept>

namespace {

// The error correction the Mac app draws with, M, on ZXing's scale of 0 to 8.
constexpr int errorCorrection = 4;
// The modules of empty space the standard asks for around a code.
constexpr int quietZone = 4;

} // namespace

namespace QRCode {

QImage image(const QString& text) {
    if (text.isEmpty()) {
        return {};
    }
    try {
        const ZXing::BitMatrix matrix = ZXing::MultiFormatWriter(ZXing::BarcodeFormat::QRCode)
                                            .setEncoding(ZXing::CharacterSet::UTF8)
                                            .setEccLevel(errorCorrection)
                                            .setMargin(0)
                                            .encode(text.toStdString(), 0, 0);
        QImage drawn(matrix.width(), matrix.height(), QImage::Format_Grayscale8);
        for (int y = 0; y < matrix.height(); ++y) {
            for (int x = 0; x < matrix.width(); ++x) {
                drawn.setPixelColor(x, y, matrix.get(x, y) ? Qt::black : Qt::white);
            }
        }
        return drawn;
    } catch (const std::exception&) {
        return {};
    }
}

std::optional<QString> read(const QImage& picture) {
    if (picture.isNull()) {
        return std::nullopt;
    }
    const QImage gray = picture.convertToFormat(QImage::Format_Grayscale8);
    const ZXing::ImageView view(gray.constBits(), gray.width(), gray.height(), ZXing::ImageFormat::Lum,
                                static_cast<int>(gray.bytesPerLine()));
    const ZXing::Barcode barcode = ZXing::ReadBarcode(view, ZXing::ReaderOptions().setFormats(ZXing::BarcodeFormat::QRCode));
    if (!barcode.isValid()) {
        return std::nullopt;
    }
    return QString::fromStdString(barcode.text());
}

} // namespace QRCode

QRCodeView::QRCodeView(QQuickItem* parent) : QQuickPaintedItem(parent) {}

void QRCodeView::setText(const QString& text) {
    if (text == m_text) {
        return;
    }
    m_text = text;
    m_image = QRCode::image(text);
    emit textChanged();
    update();
}

void QRCodeView::paint(QPainter* painter) {
    if (m_image.isNull()) {
        return;
    }
    // Dark on light whatever the theme, since a scanner needs the contrast.
    painter->fillRect(boundingRect(), Qt::white);
    const int modules = m_image.width() + (2 * quietZone);
    const double side = std::min(width(), height());
    const double scale = side / modules;
    const QRectF code((width() - side) / 2 + (quietZone * scale), (height() - side) / 2 + (quietZone * scale), m_image.width() * scale,
                      m_image.height() * scale);
    painter->drawImage(code, m_image);
}
