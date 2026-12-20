#include "Session/Transcript/WholePixels.h"

#include <QQuickWindow>

#include <algorithm>
#include <cmath>

QRectF WholePixels::inside(const QRectF& rect, qreal scale) {
    // What an edge already on a pixel can be off by, from the division below.
    constexpr qreal slack = 0.01;
    const qreal left = std::ceil((rect.left() * scale) - slack);
    const qreal top = std::ceil((rect.top() * scale) - slack);
    const qreal right = std::max(left, std::floor((rect.right() * scale) + slack));
    const qreal bottom = std::max(top, std::floor((rect.bottom() * scale) + slack));
    return {left / scale, top / scale, (right - left) / scale, (bottom - top) / scale};
}

void WholePixels::geometryChange(const QRectF& newGeometry, const QRectF& oldGeometry) {
    QQuickItem::geometryChange(newGeometry, oldGeometry);
    find();
}

void WholePixels::itemChange(ItemChange change, const ItemChangeData& data) {
    QQuickItem::itemChange(change, data);
    if (change == ItemSceneChange) {
        disconnect(m_frames);
        if (data.window != nullptr) {
            // What it's in can move without it hearing, so it looks before each frame.
            m_frames = connect(data.window, &QQuickWindow::afterAnimating, this, &WholePixels::find);
        }
        find();
    } else if (change == ItemDevicePixelRatioHasChanged) {
        find();
    }
}

void WholePixels::find() {
    const QRectF whole(0, 0, width(), height());
    const QRectF area =
        window() == nullptr ? whole : mapRectFromScene(inside(mapRectToScene(whole), window()->effectiveDevicePixelRatio()));
    if (area != m_area) {
        m_area = area;
        emit areaChanged();
    }
}
