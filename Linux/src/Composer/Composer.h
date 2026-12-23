#pragma once

#include "Composer/ContextFullness.h"
#include "Composer/PromptAttachment.h"
#include "Composer/PromptCompleter.h"
#include "Composer/PromptDocument.h"
#include "Composer/SessionPickers.h"
#include "NewSession/SessionDraft.h"
#include "QuickLook/QuickLook.h"
#include "Session/Files/FileDownloads.h"
#include "Session/SessionFollower.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QUrl>
#include <QWindow>
#include <QtQmlIntegration>

#include <optional>

// The prompt box under a session's transcript, or in a draft's tab, where its first send starts the
// session: the text, its attachments, and the session's mode, model, and effort. A tab holds it, so an
// unsent prompt outlasts the box's view. A prompt that fails stays in the box to send again.
class Composer : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A tab has one")

    Q_PROPERTY(PromptDocument* prompt READ prompt CONSTANT)
    Q_PROPERTY(PromptCompleter* completer READ completer CONSTANT)

    Q_PROPERTY(bool isEmpty READ isEmpty NOTIFY textChanged)
    // The prompt the harness predicts next, for the empty box, or empty.
    Q_PROPERTY(QString suggestion READ suggestion NOTIFY textChanged)
    // What a completed command takes after it, until something's typed there, or empty.
    Q_PROPERTY(QString commandHint READ commandHint NOTIFY textChanged)
    Q_PROPERTY(QString placeholder READ placeholder NOTIFY textChanged)
    Q_PROPERTY(bool canSend READ canSend NOTIFY textChanged)
    // Stop takes Send's place while a turn runs and there's nothing to send.
    Q_PROPERTY(bool stops READ stops NOTIFY textChanged)
    Q_PROPERTY(bool isSending READ isSending NOTIFY textChanged)
    Q_PROPERTY(QString sendHelp READ sendHelp NOTIFY textChanged)
    // What sending does to the permission requests and forms waiting, or empty when none are.
    Q_PROPERTY(QString setAsideNote READ setAsideNote NOTIFY textChanged)
    Q_PROPERTY(QString failure READ failure NOTIFY textChanged)
    // A terminal has the session open, so nothing can be sent.
    Q_PROPERTY(bool isHeld READ isHeld NOTIFY textChanged)
    Q_PROPERTY(bool isTurnRunning READ isTurnRunning NOTIFY textChanged)
    Q_PROPERTY(QString queuedNote READ queuedNote NOTIFY textChanged)

    Q_PROPERTY(QList<PromptAttachment*> attachments READ attachments NOTIFY attachmentsChanged)
    Q_PROPERTY(bool hasAttachments READ hasAttachments NOTIFY attachmentsChanged)

    Q_PROPERTY(OptionMenu mode READ mode NOTIFY optionsChanged)
    Q_PROPERTY(OptionMenu model READ model NOTIFY optionsChanged)
    Q_PROPERTY(OptionMenu effort READ effort NOTIFY optionsChanged)
    Q_PROPERTY(ContextFullness context READ context NOTIFY optionsChanged)
    Q_PROPERTY(bool canCompact READ canCompact NOTIFY optionsChanged)
    // Where the session runs, which a draft shows where it's chosen instead.
    Q_PROPERTY(QString runnerName READ runnerName NOTIFY optionsChanged)
    Q_PROPERTY(QString folder READ folder NOTIFY optionsChanged)

public:
    // A key the box handles before its editor does.
    enum class Key : quint8 { Send, SendStopping, Escape, Up, Down, Right, Tab };
    Q_ENUM(Key)

    Composer(FileDownloads& downloads, QuickLook& quickLook, QObject* parent = nullptr);

    // What it sends to. A draft's composer moves to the session the draft started.
    void sendTo(SessionFollower* follower);
    void sendTo(SessionDraft* draft);

    [[nodiscard]] PromptDocument* prompt() { return &m_prompt; }
    [[nodiscard]] PromptCompleter* completer() { return &m_completer; }

    [[nodiscard]] bool isEmpty() const { return m_prompt.isEmpty(); }
    [[nodiscard]] QString suggestion() const;
    [[nodiscard]] QString commandHint() const;
    [[nodiscard]] QString placeholder() const;
    [[nodiscard]] bool canSend() const;
    [[nodiscard]] bool stops() const;
    [[nodiscard]] bool isSending() const { return m_isSending; }
    [[nodiscard]] QString sendHelp() const;
    [[nodiscard]] QString setAsideNote() const;
    [[nodiscard]] QString failure() const { return m_failure; }
    [[nodiscard]] bool isHeld() const;
    [[nodiscard]] bool isTurnRunning() const { return m_follower != nullptr && m_follower->isTurnRunning(); }
    [[nodiscard]] QString queuedNote() const;
    [[nodiscard]] const QList<PromptAttachment*>& attachments() const { return m_attachments; }
    [[nodiscard]] bool hasAttachments() const { return !m_attachments.isEmpty(); }
    [[nodiscard]] OptionMenu mode() const { return m_shown.mode; }
    [[nodiscard]] OptionMenu model() const { return m_shown.model; }
    [[nodiscard]] OptionMenu effort() const { return m_shown.effort; }
    [[nodiscard]] ContextFullness context() const { return m_shown.context; }
    [[nodiscard]] bool canCompact() const { return m_shown.canCompact; }
    [[nodiscard]] QString runnerName() const { return m_shown.runnerName; }
    [[nodiscard]] QString folder() const { return m_shown.folder; }
    // The session's own options once it's open in its line, and until then what the line last offered,
    // with the changes held for the first send.
    [[nodiscard]] SessionOptions options() const;

    // Answers whether the box handled it, so the editor leaves it alone.
    Q_INVOKABLE bool handle(Composer::Key key);
    Q_INVOKABLE void send(bool stoppingTurn = false);
    Q_INVOKABLE void stopTurn();
    // Sends a slash command on its own, leaving whatever is in the box where it is.
    Q_INVOKABLE void run(const QString& command);
    Q_INVOKABLE void takeSuggestion();
    // Chooses a value in one of the menus above, by its `configId`. One with less oversight is asked
    // about first, with `confirmationNeeded`.
    Q_INVOKABLE void choose(const QString& configId, const QString& value);
    Q_INVOKABLE void confirmChoice();

    // Attaches what's copied. False when it's text for the editor to paste.
    Q_INVOKABLE bool paste();
    // Whether there's something to paste the editor couldn't.
    Q_INVOKABLE [[nodiscard]] static bool canPasteAttachment();
    Q_INVOKABLE void attach(const QList<QUrl>& files);
    Q_INVOKABLE void chooseFiles(QWindow* window);
    Q_INVOKABLE void remove(PromptAttachment* attachment);
    // An image in Quick Look, and anything else in the app the desktop opens it with.
    Q_INVOKABLE void open(PromptAttachment* attachment);
    // Dropped files' paths in place of the selection, with those holding spaces quoted so the agent reads
    // each as one.
    Q_INVOKABLE void insertPaths(const QList<QUrl>& files, int selectionStart, int selectionEnd);
    // By the number of `MarkdownFormatting::Style`.
    Q_INVOKABLE void format(int style, int selectionStart, int selectionEnd);

signals:
    // The text, or what the box says and offers about sending it.
    void textChanged();
    void attachmentsChanged();
    void optionsChanged();
    void confirmationNeeded(const QString& title, const QString& message, const QString& action);
    // For the transcript to follow the reply.
    void sending();

private:
    struct Submission {
        QString text;
        QList<PromptAttachment*> attachments;
        QList<PersonRequest> waiting;
        bool stopsTurn = false;
        // From the box, which empties once it's sent.
        bool isFromBox = false;
    };
    // What the pickers and the footer last showed, so views hear only of a change.
    struct Shown {
        OptionMenu mode;
        OptionMenu model;
        OptionMenu effort;
        ContextFullness context;
        bool canCompact = false;
        QString runnerName;
        QString folder;

        bool operator==(const Shown&) const = default;
    };

    void update();
    [[nodiscard]] RunnerLink* link() const;
    [[nodiscard]] std::optional<Line> line() const;
    [[nodiscard]] QString sessionFolder() const;
    // The session's commands once it has sent them, and until then the ones its line last offered.
    [[nodiscard]] QList<SessionCommand> commands() const;
    void add(const QList<PromptAttachment*>& attachments);
    void apply(const OptionChange& change);
    QCoro::Task<> applyNow(OptionChange change);
    QCoro::Task<> stop();
    QCoro::Task<> submit(Submission submission);
    // The follower to send to, which a draft starts on its first send, or why it couldn't.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> deliver(Submission submission);
    void finish(const Submission& submission);
    QCoro::Task<> askForFiles(QPointer<QWindow> window);

    FileDownloads& m_downloads;
    QuickLook& m_quickLook;
    PromptDocument m_prompt;
    PromptCompleter m_completer;
    QPointer<SessionFollower> m_follower;
    QPointer<SessionDraft> m_draft;
    QList<PromptAttachment*> m_attachments;
    // Choices made while the session isn't open in its line, which the first send applies. A draft holds
    // its own.
    QList<OptionChange> m_held;
    std::optional<OptionChange> m_confirming;
    // The suggestion showing when a prompt was sent, or Escape was pressed, hidden until the harness
    // predicts the next one.
    QString m_dismissedSuggestion;
    QString m_promptKey;
    QString m_failure;
    bool m_isSending = false;
    Shown m_shown;
};
