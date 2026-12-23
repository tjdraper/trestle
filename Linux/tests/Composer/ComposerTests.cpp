#include "../Session/LongSession.h"
#include "Composer/Composer.h"

#include <QElapsedTimer>
#include <QQmlComponent>
#include <QQmlEngine>
#include <QSignalSpy>
#include <QTemporaryDir>
#include <QTextBlock>
#include <QTextLayout>

namespace {

using MarkdownFormatting::Style;

// A composer sending to a session that's open on a runner in memory.
struct Sending {
    Sending() {
        QJsonObject line = FakeRunner::line(QStringLiteral("authenticated"));
        const auto mode = [](const QString& id) {
            return QJsonObject{{QStringLiteral("value"), id}, {QStringLiteral("name"), id.toUpper()}};
        };
        const QJsonObject modes{{QStringLiteral("id"), QStringLiteral("mode")},
                                {QStringLiteral("name"), QStringLiteral("Mode")},
                                {QStringLiteral("category"), QStringLiteral("mode")},
                                {QStringLiteral("type"), QStringLiteral("select")},
                                {QStringLiteral("currentValue"), QStringLiteral("default")},
                                {QStringLiteral("options"), QJsonArray{mode(QStringLiteral("plan")), mode(QStringLiteral("default")),
                                                                       mode(QStringLiteral("bypass"))}}};
        const QJsonArray order{QStringLiteral("plan"), QStringLiteral("default"), QStringLiteral("bypass")};
        const QJsonObject review{{QStringLiteral("name"), QStringLiteral("review")},
                                 {QStringLiteral("input"), QJsonObject{{QStringLiteral("hint"), QStringLiteral("PR number")}}}};
        session.acp = {{QStringLiteral("configOptions"), QJsonArray{modes}}};
        line.insert(u"offered", QJsonObject{{QStringLiteral("acp"), session.acp}, {QStringLiteral("commands"), QJsonArray{review}}});
        line.insert(u"oversight", QJsonObject{{QStringLiteral("modes"), order},
                                              {QStringLiteral("configOptions"), QJsonObject{{QStringLiteral("mode"), order}}}});
        line.insert(u"settingsCommands", QJsonArray{QStringLiteral("mcp")});
        session.runner.answers.insert(QStringLiteral("lines/list"), FakeRunner::result({{QStringLiteral("lines"), QJsonArray{line}}}));
    }

    [[nodiscard]] bool open() {
        if (!session.open()) {
            return false;
        }
        composer.sendTo(session.follower.get());
        return true;
    }
    void type(const QString& text) {
        const int end = composer.prompt()->document().characterCount() - 1;
        composer.prompt()->insert(end, end, text);
        composer.prompt()->setCaret(end + static_cast<int>(text.size()));
    }
    [[nodiscard]] QStringList methods() const {
        QStringList methods;
        for (const QJsonObject& request : session.runner.asked) {
            methods.append(request.value(u"method").toString());
        }
        return methods;
    }
    [[nodiscard]] QList<QJsonObject> prompts() const { return session.runner.paramsOf(QStringLiteral("session/prompt")); }

    QTemporaryDir folder;
    FileDownloads downloads{folder.filePath(QStringLiteral("downloads"))};
    LongSession session;
    QuickLook quickLook{downloads};
    Composer composer{downloads, quickLook};
};

} // namespace

class ComposerTests : public QObject {
    Q_OBJECT

private slots:
    void theFirstSendOpensTheSessionInItsLineAndAppliesWhatWasChosen() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        const bool wasReadOnly = sending.session.runner.paramsOf(QStringLiteral("session/open")).constFirst().value(u"readOnly").toBool();
        sending.composer.choose(QStringLiteral("mode"), QStringLiteral("plan"));
        const qsizetype changedBefore = sending.session.runner.paramsOf(QStringLiteral("session/setOption")).size();
        sending.type(QStringLiteral("Write a README"));

        // Act
        sending.composer.send();
        QTRY_COMPARE(sending.prompts().size(), 1);

        // Assert
        QVERIFY(wasReadOnly);
        QCOMPARE(changedBefore, 0);
        QCOMPARE(sending.composer.mode().current, QStringLiteral("plan"));
        QVERIFY(!sending.session.runner.paramsOf(QStringLiteral("session/open")).constLast().contains(u"readOnly"));
        const QStringList methods = sending.methods();
        QVERIFY(methods.lastIndexOf(QStringLiteral("session/open")) < methods.indexOf(QStringLiteral("session/setOption")));
        QVERIFY(methods.indexOf(QStringLiteral("session/setOption")) < methods.indexOf(QStringLiteral("session/prompt")));
        QTRY_VERIFY(sending.composer.isEmpty());
        QVERIFY(!sending.prompts().constFirst().contains(u"byPerson"));
    }

    void aModeWithLessOversightIsAskedAboutFirst() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        QSignalSpy asked(&sending.composer, &Composer::confirmationNeeded);

        // Act
        sending.composer.choose(QStringLiteral("mode"), QStringLiteral("bypass"));
        const QString unconfirmed = sending.composer.mode().current;
        sending.type(QStringLiteral("/mcp"));
        sending.composer.confirmChoice();
        sending.composer.send();
        QTRY_COMPARE(sending.prompts().size(), 1);

        // Assert
        QCOMPARE(asked.size(), 1);
        QCOMPARE(unconfirmed, QStringLiteral("default"));
        QVERIFY(sending.session.runner.paramsOf(QStringLiteral("session/setOption")).constFirst().value(u"byPerson").toBool());
        // A settings command carries the say-so of the person who typed it.
        QVERIFY(sending.prompts().constFirst().value(u"byPerson").toBool());
    }

    void aFileGoesUpBeforeThePromptThatNamesIt() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        sending.session.runner.answers.insert(
            QStringLiteral("attachment/start"),
            FakeRunner::result({{QStringLiteral("attachmentId"), QStringLiteral("at_1")}, {QStringLiteral("chunkSize"), 4}}));
        const QString path = sending.folder.filePath(QStringLiteral("notes.txt"));
        QFile file(path);
        QVERIFY(file.open(QIODevice::WriteOnly));
        file.write("123456789");
        file.close();

        // Act
        sending.composer.attach({QUrl::fromLocalFile(path), QUrl::fromLocalFile(sending.folder.path())});
        const qsizetype attached = sending.composer.attachments().size();
        sending.composer.send();
        QTRY_COMPARE(sending.prompts().size(), 1);

        // Assert
        QCOMPARE(attached, 1);
        QCOMPARE(sending.session.runner.paramsOf(QStringLiteral("attachment/append")).size(), 3);
        const QJsonObject start = sending.session.runner.paramsOf(QStringLiteral("attachment/start")).constFirst();
        QCOMPARE(start.value(u"sha256").toString(), QStringLiteral("FeKw08M4keuw8e9gnsQZQgwg4yDOlMZfvIwzEkSOsiU="));
        QCOMPARE(sending.session.runner.paramsOf(QStringLiteral("attachment/append")).constLast().value(u"offset").toInt(), 8);
        const QJsonObject link = sending.prompts().constFirst().value(u"prompt").toArray().at(0).toObject();
        QCOMPARE(link.value(u"uri").toString(), QStringLiteral("trestle-attachment:at_1"));
        QTRY_VERIFY(sending.composer.attachments().isEmpty());
    }

    void aRefusedFileStaysWithItsReasonAndNothingIsSent() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        sending.session.runner.answers.insert(QStringLiteral("attachment/start"),
                                              FakeRunner::error(1030, QStringLiteral("That file is too large.")));
        QMimeData image;
        image.setImageData(QImage(2, 2, QImage::Format_RGB32));
        QMimeData text;
        text.setText(QString(PromptAttachment::longPasteLength + 1, u'x'));
        const QList<PromptAttachment*> pasted = PromptAttachment::reading(image, this) + PromptAttachment::reading(text, this);
        sending.composer.attach({QUrl::fromLocalFile(QStringLiteral("/proc/self/status"))});

        // Act
        sending.composer.send();

        // Assert
        QTRY_VERIFY(!sending.composer.isSending());
        QCOMPARE(sending.composer.attachments().constFirst()->failure(), QStringLiteral("That file is too large."));
        QVERIFY(sending.composer.failure().isEmpty());
        QVERIFY(sending.prompts().isEmpty());
        QCOMPARE(pasted.size(), 2);
        QCOMPARE(pasted.constFirst()->mimeType(), QStringLiteral("image/png"));
        QCOMPARE(pasted.constLast()->name(), QStringLiteral("Pasted Text.txt"));
    }

    void anImageCopiedAsItsBytesAttachesAsItIs() {
        // Arrange
        const QByteArray jpeg = QByteArrayLiteral("\xFF\xD8\xFF\xE0 bytes of a JPEG");
        QMimeData copied;
        copied.setData(QStringLiteral("image/jpeg"), jpeg);

        // Act
        const bool canRead = PromptAttachment::canRead(copied);
        const QList<PromptAttachment*> pasted = PromptAttachment::reading(copied, this);

        // Assert
        QVERIFY(canRead);
        QCOMPARE(pasted.size(), 1);
        QCOMPARE(pasted.constFirst()->mimeType(), QStringLiteral("image/jpeg"));
        QCOMPARE(pasted.constFirst()->data(), jpeg);
        QCOMPARE(pasted.constFirst()->name(), QStringLiteral("Pasted Image.jpg"));
    }

    void commandsAndFilesCompleteAndAMentionSendsAsALink() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        sending.session.runner.answers.insert(
            QStringLiteral("files/search"),
            FakeRunner::result(
                {{QStringLiteral("files"), QJsonArray{QJsonObject{{QStringLiteral("path"), QStringLiteral("src/a b.cpp")}},
                                                      QJsonObject{{QStringLiteral("path"), QStringLiteral("src/main.cpp")}}}}}));

        // Act
        sending.type(QStringLiteral("/rev"));
        const qsizetype commands = sending.composer.completer()->items().size();
        const bool completed = sending.composer.handle(Composer::Key::Tab);
        const QString command = sending.composer.prompt()->text();
        const QString hint = sending.composer.commandHint();
        sending.composer.prompt()->setCaret(static_cast<int>(command.size()));
        sending.type(QStringLiteral("@ma"));
        QTRY_COMPARE(sending.composer.completer()->items().size(), 2);
        sending.composer.handle(Composer::Key::Down);
        sending.composer.handle(Composer::Key::Send);
        sending.type(QStringLiteral("please"));
        sending.composer.send();
        QTRY_COMPARE(sending.prompts().size(), 1);

        // Assert
        QCOMPARE(commands, 1);
        QVERIFY(completed);
        QCOMPARE(command, QStringLiteral("/review "));
        QCOMPARE(hint, QStringLiteral("PR number"));
        const QJsonArray blocks = sending.prompts().constFirst().value(u"prompt").toArray();
        QCOMPARE(blocks.size(), 3);
        QCOMPARE(blocks.at(1).toObject().value(u"uri").toString(), QStringLiteral("file:///home/someone/notes/src/main.cpp"));
        QCOMPARE(blocks.at(2).toObject().value(u"text").toString(), QStringLiteral(" please"));
    }

    void aMentionNobodyChoseStaysText() {
        // Act
        const QJsonArray blocks =
            MentionedPrompt::blocks(QStringLiteral("ask me@home or @src/a"), {QStringLiteral("home")}, QStringLiteral("/p"));

        // Assert
        QCOMPARE(blocks.size(), 1);
        QCOMPARE(blocks.at(0).toObject().value(u"text").toString(), QStringLiteral("ask me@home or @src/a"));
    }

    void sendingSetsAsideWhatWaitedButNeverDeniesForGood() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        const auto option = [](const QString& id, const QString& kind) {
            return QJsonObject{{QStringLiteral("optionId"), id}, {QStringLiteral("kind"), kind}};
        };
        const QJsonArray options{option(QStringLiteral("never"), QStringLiteral("reject_always")),
                                 option(QStringLiteral("no"), QStringLiteral("reject_once"))};
        sending.session.runner.notify(QStringLiteral("permission/requested"),
                                      {{QStringLiteral("sessionId"), LongSession::id()},
                                       {QStringLiteral("permissionId"), QStringLiteral("pr_1")},
                                       {QStringLiteral("request"), QJsonObject{{QStringLiteral("options"), options}}}});
        QTRY_VERIFY(!sending.composer.setAsideNote().isEmpty());
        sending.type(QStringLiteral("Do this instead"));

        // Act
        sending.composer.send();
        QTRY_COMPARE(sending.session.runner.paramsOf(QStringLiteral("permission/answer")).size(), 1);

        // Assert
        const QJsonObject answer = sending.session.runner.paramsOf(QStringLiteral("permission/answer")).constFirst();
        QCOMPARE(answer.value(u"outcome").toObject().value(u"optionId").toString(), QStringLiteral("no"));
        QVERIFY(sending.methods().indexOf(QStringLiteral("session/prompt")) <
                sending.methods().indexOf(QStringLiteral("permission/answer")));
    }

    void aRunningTurnStopsAndReturnGoesIntoACodeBlock() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        sending.session.runner.notify(QStringLiteral("session/state"), {{QStringLiteral("sessionId"), LongSession::id()},
                                                                        {QStringLiteral("state"), QStringLiteral("running")}});
        QTRY_VERIFY(sending.composer.stops());

        // Act
        const bool escaped = sending.composer.handle(Composer::Key::Escape);
        QTRY_COMPARE(sending.session.runner.paramsOf(QStringLiteral("session/cancel")).size(), 1);
        sending.type(QStringLiteral("```\ncode"));
        const bool sentInFence = sending.composer.handle(Composer::Key::Send);
        sending.type(QStringLiteral("\n```"));
        const bool sentAfter = sending.composer.handle(Composer::Key::Send);

        // Assert
        QVERIFY(escaped);
        QVERIFY(!sentInFence);
        QVERIFY(sentAfter);
        QVERIFY(!sending.composer.stops());
    }

    void theSuggestionFillsInWithoutSending() {
        // Arrange
        Sending sending;
        QVERIFY(sending.open());
        const auto suggest = [&sending](const QString& text) {
            const QJsonObject block{{QStringLiteral("type"), QStringLiteral("text")}, {QStringLiteral("text"), text}};
            const QJsonObject suggestion{{QStringLiteral("prompt"), QJsonArray{block}}};
            sending.session.runner.notify(
                QStringLiteral("session/event"),
                {{QStringLiteral("sessionId"), LongSession::id()},
                 {QStringLiteral("position"), QStringLiteral("s1:101")},
                 {QStringLiteral("update"), QJsonObject{{QStringLiteral("sessionUpdate"), QStringLiteral("prompt_suggestions_update")},
                                                        {QStringLiteral("suggestions"), QJsonArray{suggestion}}}}});
        };
        suggest(QStringLiteral("Run the tests"));
        QTRY_COMPARE(sending.composer.suggestion(), QStringLiteral("Run the tests"));

        // Act
        sending.composer.handle(Composer::Key::Escape);
        const QString dismissed = sending.composer.suggestion();
        suggest(QStringLiteral("Commit it"));
        QTRY_COMPARE(sending.composer.suggestion(), QStringLiteral("Commit it"));
        sending.composer.handle(Composer::Key::Tab);

        // Assert
        QVERIFY(dismissed.isEmpty());
        QCOMPARE(sending.composer.prompt()->text(), QStringLiteral("Commit it"));
        QVERIFY(sending.prompts().isEmpty());
    }

    void droppedPathsWithSpacesAreQuoted() {
        // Arrange
        Sending sending;

        // Act
        sending.composer.insertPaths({QUrl::fromLocalFile(QStringLiteral("/a/b.txt")), QUrl::fromLocalFile(QStringLiteral("/a b/c.txt"))},
                                     0, 0);

        // Assert
        QCOMPARE(sending.composer.prompt()->text(), QStringLiteral("/a/b.txt \"/a b/c.txt\" "));
    }

    void formattingWrapsAndUnwraps_data() {
        QTest::addColumn<int>("style");
        QTest::addColumn<QString>("before");
        QTest::addColumn<int>("start");
        QTest::addColumn<int>("length");
        QTest::addColumn<QString>("after");
        const auto row = [](const char* name, Style style, const QString& before, int start, int length, const QString& after) {
            QTest::newRow(name) << static_cast<int>(style) << before << start << length << after;
        };
        row("bold", Style::Bold, QStringLiteral("a word"), 2, 4, QStringLiteral("a **word**"));
        row("unbold outside", Style::Bold, QStringLiteral("a **word**"), 4, 4, QStringLiteral("a word"));
        row("italic leaves bold alone", Style::Italic, QStringLiteral("__a__"), 0, 5, QStringLiteral("___a___"));
        row("bullets", Style::BulletList, QStringLiteral("a\n\nb"), 0, 4, QStringLiteral("- a\n\n- b"));
        row("unbullets", Style::BulletList, QStringLiteral("- a\n- b"), 0, 7, QStringLiteral("a\nb"));
        row("numbers", Style::NumberedList, QStringLiteral("a\nb\n"), 0, 3, QStringLiteral("1. a\n2. b\n"));
        row("fence", Style::CodeBlock, QStringLiteral("x\ny\n"), 0, 1, QStringLiteral("```\nx\n```\ny\n"));
        row("unfence", Style::CodeBlock, QStringLiteral("```\nx\n```"), 0, 9, QStringLiteral("x"));
        row("link", Style::Link, QStringLiteral("here"), 0, 4, QStringLiteral("[here]()"));
    }

    void formattingWrapsAndUnwraps() {
        // Arrange
        QFETCH(const int, style);
        QFETCH(const QString, before);
        QFETCH(const int, start);
        QFETCH(const int, length);
        QFETCH(const QString, after);

        // Act
        const MarkdownFormatting::Edit edit =
            MarkdownFormatting::edit(static_cast<Style>(style), before, {.start = start, .length = length});

        // Assert
        QString changed = before;
        changed.replace(edit.range.start, edit.range.length, edit.replacement);
        QCOMPARE(changed, after);
        QVERIFY(edit.selection.end() <= changed.size());
    }

    void onlyACompleteCodeBlockIsDrawnAsOne() {
        // Arrange
        PromptDocument prompt;
        prompt.setColors({{QStringLiteral("accent"), QColor(Qt::red)}, {QStringLiteral("tertiaryText"), QColor(Qt::gray)}});

        // Act
        prompt.insert(0, 0, QStringLiteral("/go **now**\n```\n# not a heading"));
        const qsizetype open = prompt.codeBlocks().size();
        const int end = prompt.document().characterCount() - 1;
        prompt.insert(end, end, QStringLiteral("\n```"));
        QTest::qWait(10);

        // Assert
        QCOMPARE(open, 0);
        QCOMPARE(prompt.codeBlocks().size(), 1);
        const QList<QTextLayout::FormatRange> first = prompt.document().begin().layout()->formats();
        QCOMPARE(first.constFirst().format.foreground().color(), QColor(Qt::red));
        const QList<QTextLayout::FormatRange> inside = prompt.document().findBlockByNumber(2).layout()->formats();
        QVERIFY(inside.constFirst().format.fontFixedPitch());
        QVERIFY(inside.constFirst().format.fontWeight() != QFont::Bold);
    }

    void quotedLinesAreDrawnAsOneQuoteOutsideCode() {
        // Arrange
        PromptDocument prompt;
        const QString before = QStringLiteral("a > b\n");
        const QString quote = QStringLiteral("> one\n  > two");
        const QString after = QStringLiteral("\n    > too deep\n```\n> code\n```\n> three");

        // Act
        prompt.insert(0, 0, before + quote + after);

        // Assert
        const QVariantList quotes = prompt.quotes();
        QCOMPARE(quotes.size(), 2);
        QCOMPARE(quotes.constFirst().toMap().value(QStringLiteral("start")).toInt(), before.size());
        QCOMPARE(quotes.constFirst().toMap().value(QStringLiteral("end")).toInt(), before.size() + quote.size());
        prompt.clear();
        QVERIFY(prompt.quotes().isEmpty());
    }

    void typedPunctuationTurnsSmartOutsideCode_data() {
        QTest::addColumn<QString>("typed");
        QTest::addColumn<QString>("expected");
        const auto row = [](const char* name, const char16_t* typed, const char16_t* expected) {
            QTest::newRow(name) << QString::fromUtf16(typed) << QString::fromUtf16(expected);
        };
        row("a pair", u"say \"hi\" now", u"say \u201Chi\u201D now");
        row("single quotes and an apostrophe", u"'it's'", u"\u2018it\u2019s\u2019");
        row("one inside another", u"\"'a' b\"", u"\u201C\u2018a\u2019 b\u201D");
        row("an empty pair", u"\"\"", u"\u201C\u201D");
        row("in parentheses", u"(\"a\")", u"(\u201Ca\u201D)");
        row("around emphasis", u"\"**a**\"", u"\u201C**a**\u201D");
        row("inside emphasis", u"**\"a\"**", u"**\u201Ca\u201D**");
        row("on a new line", u"a\n\"b\"", u"a\n\u201Cb\u201D");
        row("after a slash", u"a/\"b\"", u"a/\u201Cb\u201D");
        row("a dash", u"a -- b--c", u"a \u2014 b\u2014c");
        row("a dash before a quote", u"a--\"b\"", u"a\u2014\u201Cb\u201D");
        row("a dash before a new line", u"a --\nb", u"a \u2014\nb");
        row("three hyphens and four", u"a---b----c", u"a\u2014b\u2014\u2014c");
        row("one hyphen", u"- a-b", u"- a-b");
        row("hyphens with nothing after them", u"a --", u"a --");
        row("hyphens in inline code", u"`ls --all` -- b", u"`ls --all` \u2014 b");
        row("hyphens in a code block", u"```\nls --all\n```", u"```\nls --all\n```");
        row("in inline code", u"`a \"b\"` \"c\"", u"`a \"b\"` \u201Cc\u201D");
        row("in a code block", u"```\n\"a\"\n```\n\"b\"", u"```\n\"a\"\n```\n\u201Cb\u201D");
    }

    void typedPunctuationTurnsSmartOutsideCode() {
        // Arrange
        QFETCH(const QString, typed);
        QFETCH(const QString, expected);
        PromptDocument prompt;

        // Act
        for (const QChar each : typed) {
            const int end = prompt.document().characterCount() - 1;
            if (!prompt.typeSmartly(end, end, each)) {
                prompt.insert(end, end, each);
            }
        }

        // Assert
        QCOMPARE(prompt.text(), expected);
    }

    void undoGivesBackThePunctuationTyped() {
        // Arrange
        PromptDocument prompt;
        QQmlEngine engine;
        QQmlComponent component(&engine);
        component.setData("import QtQuick\nTextEdit {}", QUrl());
        const std::unique_ptr<QObject> editor(component.create());
        QVERIFY2(editor, qPrintable(component.errorString()));
        prompt.attach(editor->property("textDocument").value<QQuickTextDocument*>(), QFont());
        prompt.insert(0, 0, QStringLiteral("6 foot"));

        // Act
        const bool typedQuote = prompt.typeSmartly(2, 6, QStringLiteral("\""));
        const QString curly = prompt.text();
        QMetaObject::invokeMethod(editor.get(), "undo");
        const QString straight = prompt.text();
        QMetaObject::invokeMethod(editor.get(), "undo");

        // Assert
        QCOMPARE(curly, QStringLiteral("6 \u201C"));
        QCOMPARE(straight, QStringLiteral("6 \""));
        QVERIFY(typedQuote);
        QCOMPARE(prompt.text(), QStringLiteral("6 foot"));
        prompt.insert(0, 6, QStringLiteral("a --"));
        QVERIFY(prompt.typeSmartly(4, 4, QStringLiteral(" ")));
        QCOMPARE(prompt.text(), QStringLiteral("a \u2014 "));
        QMetaObject::invokeMethod(editor.get(), "undo");
        QCOMPARE(prompt.text(), QStringLiteral("a -- "));
    }

    void thePromptTakesItsEditorsTextSize() {
        // Arrange
        PromptDocument prompt;
        QQmlEngine engine;
        QQmlComponent component(&engine);
        component.setData("import QtQuick\nTextEdit { font.pixelSize: 22 }", QUrl());
        const std::unique_ptr<QObject> editor(component.create());
        QVERIFY2(editor, qPrintable(component.errorString()));
        auto font = editor->property("font").value<QFont>();

        // Act
        prompt.attach(editor->property("textDocument").value<QQuickTextDocument*>(), font);

        // Assert
        QCOMPARE(prompt.document().defaultFont().pixelSize(), 22);
        font.setPixelSize(30);
        editor->setProperty("font", font);
        QCOMPARE(prompt.document().defaultFont().pixelSize(), 30);
    }

    void typingInALongPromptStaysQuick() {
        // Arrange
        PromptDocument prompt;
        prompt.insert(0, 0, QStringLiteral("a line of a long log, with **some** `code`\n").repeated(20000));
        QTest::qWait(1);
        QElapsedTimer took;
        constexpr qint64 keys = 20;

        // Act
        took.start();
        for (qint64 key = 0; key < keys; ++key) {
            prompt.insert(100, 100, QStringLiteral("x"));
        }

        // Assert: well past the size a paste attaches at, with room for a slow computer.
        QVERIFY2(took.elapsed() < 50 * keys, qPrintable(QString::number(took.elapsed())));
    }
};

QTEST_MAIN(ComposerTests)
#include "ComposerTests.moc"
