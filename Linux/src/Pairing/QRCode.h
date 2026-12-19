#pragma once

#include <QImage>
#include <QQuickPaintedItem>
#include <QString>
#include <QtQmlIntegration>

#include <optional>

// A pairing code drawn as a QR code, and read back from a picture of one.
namespace QRCode {

// One pixel for each module, without the quiet zone around it, or null for text too long for one.
[[nodiscard]] QImage image(const QString& text);
// The text of a QR code in a picture.
[[nodiscard]] std::optional<QString> read(const QImage& picture);

} // namespace QRCode

// Draws `text` as a QR code, as large as fits.
class QRCodeView : public QQuickPaintedItem {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(QString text READ text WRITE setText NOTIFY textChanged)

public:
    explicit QRCodeView(QQuickItem* parent = nullptr);

    [[nodiscard]] QString text() const { return m_text; }
    void setText(const QString& text);
    void paint(QPainter* painter) override;

signals:
    void textChanged();

private:
    QString m_text;
    QImage m_image;
};
