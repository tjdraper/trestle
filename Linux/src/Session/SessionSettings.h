#pragma once

#include <QObject>
#include <QSettings>
#include <QStringList>
#include <QVariantList>
#include <QtQmlIntegration>

// How sessions show on this computer: the conversation's default width, its text size, and the hosts
// and runners whose images load without asking (§10 of the plan).
class SessionSettings : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    // `narrow`, `medium`, `wide`, or `full`. Each window can choose its own.
    Q_PROPERTY(QString width READ width WRITE setWidth NOTIFY changed)
    Q_PROPERTY(QStringList widths READ widths CONSTANT)
    // In pixels, for every window at once.
    Q_PROPERTY(int textSize READ textSize WRITE setTextSize NOTIFY changed)
    Q_PROPERTY(int standardTextSize READ standardTextSize CONSTANT)
    Q_PROPERTY(int smallestTextSize READ smallestTextSize CONSTANT)
    Q_PROPERTY(int biggestTextSize READ biggestTextSize CONSTANT)
    // Whether code blocks start with their lines wrapped. Each block's own toggle changes it there.
    Q_PROPERTY(bool wrapsCode READ wrapsCode WRITE setWrapsCode NOTIFY changed)
    Q_PROPERTY(bool showsFormatting READ showsFormatting WRITE setShowsFormatting NOTIFY changed)
    // Whether quotes and dashes typed in a prompt turn into their typographic forms.
    Q_PROPERTY(bool usesSmartPunctuation READ usesSmartPunctuation WRITE setUsesSmartPunctuation NOTIFY changed)
    Q_PROPERTY(QStringList trustedHosts READ trustedHosts NOTIFY trustChanged)
    // Each with its `id` and `name`.
    Q_PROPERTY(QVariantList trustedRunners READ trustedRunners NOTIFY trustChanged)

public:
    explicit SessionSettings(QSettings& settings, QObject* parent = nullptr);

    [[nodiscard]] QString width() const;
    void setWidth(const QString& width);
    [[nodiscard]] static QStringList widths();
    [[nodiscard]] int textSize() const;
    // Kept in range.
    void setTextSize(int size);
    [[nodiscard]] static int standardTextSize();
    [[nodiscard]] static int smallestTextSize() { return 9; }
    [[nodiscard]] static int biggestTextSize() { return 32; }
    [[nodiscard]] bool wrapsCode() const;
    void setWrapsCode(bool wraps);
    [[nodiscard]] bool showsFormatting() const;
    void setShowsFormatting(bool shows);
    [[nodiscard]] bool usesSmartPunctuation() const;
    void setUsesSmartPunctuation(bool uses);

    [[nodiscard]] QStringList trustedHosts() const;
    void trustHost(const QString& host);
    Q_INVOKABLE void forgetHost(const QString& host);
    [[nodiscard]] QVariantList trustedRunners() const;
    [[nodiscard]] bool trustsRunner(const QString& runnerId) const;
    void trustRunner(const QString& runnerId, const QString& name);
    Q_INVOKABLE void forgetRunner(const QString& runnerId);

    // The text's width in pixels, or 0 for the whole window.
    Q_INVOKABLE static int pixels(const QString& width);

signals:
    void changed();
    void trustChanged();

private:
    void set(const QString& key, const QVariant& value);

    QSettings& m_settings;
};
