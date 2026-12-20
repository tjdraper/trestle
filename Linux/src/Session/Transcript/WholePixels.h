#pragma once

#include <QQuickItem>
#include <QRectF>
#include <QtQmlIntegration>

// Finds the part of itself that starts and ends on the screen's own pixels. Chromium draws a page in
// whole ones, so at a scale such as 1.5 a view that ends halfway through one has its page squeezed to
// fit, which blurs the text toward that end.
class WholePixels : public QQuickItem {
    Q_OBJECT
    QML_ELEMENT

    // In its own coordinates.
    Q_PROPERTY(QRectF area READ area NOTIFY areaChanged)

public:
    [[nodiscard]] QRectF area() const { return m_area; }
    // The largest rectangle of whole pixels inside `rect`, which is in the window's coordinates.
    [[nodiscard]] static QRectF inside(const QRectF& rect, qreal scale);

signals:
    void areaChanged();

protected:
    void geometryChange(const QRectF& newGeometry, const QRectF& oldGeometry) override;
    void itemChange(ItemChange change, const ItemChangeData& data) override;

private:
    void find();

    QRectF m_area;
    QMetaObject::Connection m_frames;
};
