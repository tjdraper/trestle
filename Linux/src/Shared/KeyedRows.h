#pragma once

#include <QAbstractListModel>
#include <QList>
#include <QString>
#include <QVariant>
#include <QtQmlIntegration>

// A list's rows, each with a key that stays the same as the row changes. New rows are put in place
// of the old by moving, adding, and removing only what differs, so a list that changes every second
// keeps where it was scrolled to.
class KeyedRows : public QAbstractListModel {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("Whatever shows a list makes these")

    Q_PROPERTY(int count READ count NOTIFY countChanged)

public:
    struct Row {
        QString key;
        // The heading it's under.
        QString section;
        // A gadget its delegate draws.
        QVariant value;

        bool operator==(const Row&) const = default;
    };

    enum Role : quint16 { KeyRole = Qt::UserRole + 1, SectionRole, ValueRole };

    using QAbstractListModel::QAbstractListModel;

    [[nodiscard]] int rowCount(const QModelIndex& parent = {}) const override;
    [[nodiscard]] QVariant data(const QModelIndex& index, int role) const override;
    [[nodiscard]] QHash<int, QByteArray> roleNames() const override;

    [[nodiscard]] int count() const { return static_cast<int>(m_rows.size()); }
    [[nodiscard]] const QList<Row>& rows() const { return m_rows; }
    [[nodiscard]] QStringList keys() const;
    Q_INVOKABLE [[nodiscard]] int indexOf(const QString& key) const;

    void update(const QList<Row>& rows);
    // For rows that have nothing to do with the old ones, such as another project's, which start
    // at the top.
    void replace(const QList<Row>& rows);

signals:
    void countChanged();

private:
    QList<Row> m_rows;
};
