#include "Updates/ReleaseNotes.h"

#include <QList>
#include <QTextBlock>
#include <QTextCursor>
#include <QTextFragment>

#include <ranges>

void ReleaseNotes::show(QQuickTextDocument* view, const QString& notes, const QFont& font, const QColor& linkColor) {
    m_document.setDocumentMargin(0);
    m_document.setDefaultFont(font);
    m_document.setIndentWidth(20);
    read(m_document, notes, linkColor);
    view->setTextDocument(&m_document);
}

void ReleaseNotes::read(QTextDocument& document, const QString& notes, const QColor& linkColor) {
    document.setMarkdown(notes, QTextDocument::MarkdownFeatures(QTextDocument::MarkdownDialectGitHub) | QTextDocument::MarkdownNoHTML);

    QList<QTextFragment> fragments;
    for (QTextBlock block = document.begin(); block.isValid(); block = block.next()) {
        for (auto each = block.begin(); !each.atEnd(); ++each) {
            fragments.append(each.fragment());
        }
    }
    // From the end, so replacing one doesn't move those still to come.
    for (const QTextFragment& fragment : fragments | std::views::reverse) {
        const QTextCharFormat format = fragment.charFormat();
        QTextCursor cursor(&document);
        cursor.setPosition(fragment.position());
        cursor.setPosition(fragment.position() + fragment.length(), QTextCursor::KeepAnchor);
        if (format.isImageFormat()) {
            cursor.insertText(format.stringProperty(QTextFormat::ImageAltText), QTextCharFormat());
        } else if (format.isAnchor()) {
            QTextCharFormat link;
            link.setForeground(linkColor);
            cursor.mergeCharFormat(link);
        }
    }
}
