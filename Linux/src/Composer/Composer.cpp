#include "Composer/Composer.h"

#include "Runners/FailureText.h"
#include "Session/Bar/FormQuestion.h"
#include "Session/SessionSending.h"
#include "Session/Transcript/TranscriptImages.h"
#include "Shared/PortalFileChooser.h"

#include <QClipboard>
#include <QDesktopServices>
#include <QGuiApplication>
#include <QQmlEngine>
#include <QTimer>
#include <QUuid>

#include <algorithm>
#include <utility>

Composer::Composer(FileDownloads& downloads, QuickLook& quickLook, QObject* parent)
    : QObject(parent), m_downloads(downloads), m_quickLook(quickLook), m_completer(m_prompt, [this] {
          return PromptCompleter::Place{.connection = link() == nullptr ? nullptr : link()->connection(), .folder = sessionFolder()};
      }) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    connect(&m_prompt, &PromptDocument::textChanged, this, [this] {
        m_promptKey.clear();
        emit textChanged();
    });
}

void Composer::sendTo(SessionFollower* follower) {
    if (m_draft != nullptr) {
        // Chosen while the draft's first prompt was on its way.
        m_held = m_draft->held();
    }
    m_draft = nullptr;
    m_follower = follower;
    connect(follower, &SessionFollower::changed, this, &Composer::update);
    update();
}

void Composer::sendTo(SessionDraft* draft) {
    m_draft = draft;
    connect(draft, &SessionDraft::changed, this, &Composer::update);
    update();
}

RunnerLink* Composer::link() const {
    if (m_follower != nullptr) {
        return m_follower->link();
    }
    return m_draft == nullptr ? nullptr : m_draft->link();
}

std::optional<Line> Composer::line() const {
    if (m_follower != nullptr) {
        return m_follower->line();
    }
    return link() == nullptr ? std::nullopt : link()->line(m_draft->lineId());
}

QString Composer::sessionFolder() const {
    if (m_follower != nullptr) {
        return m_follower->folder();
    }
    return m_draft == nullptr ? QString() : m_draft->folder();
}

QList<SessionCommand> Composer::commands() const {
    if (m_follower != nullptr && !m_follower->info().commands.isEmpty()) {
        return m_follower->info().commands;
    }
    return line().value_or(Line()).offeredCommands;
}

SessionOptions Composer::options() const {
    if (m_follower == nullptr && m_draft != nullptr) {
        return m_draft->options();
    }
    const SessionOptions own = m_follower == nullptr ? SessionOptions() : m_follower->info().options;
    return (own.isEmpty() ? line().value_or(Line()).offeredOptions : own).applying(m_held);
}

void Composer::update() {
    const QList<SessionCommand> offered = commands();
    m_completer.setCommands(offered);
    const SessionOptions current = options();
    Shown shown{.mode = OptionMenu::mode(current),
                .model = OptionMenu::option(current, QStringLiteral("model")),
                .effort = OptionMenu::option(current, QStringLiteral("thought_level")),
                .context = {},
                .canCompact = !isHeld() && std::ranges::find(offered, QStringLiteral("compact"), &SessionCommand::name) != offered.end(),
                .runnerName = {},
                .folder = {}};
    if (m_follower != nullptr) {
        if (const std::optional<ContextUsage>& usage = m_follower->info().usage) {
            shown.context = ContextFullness(*usage, !line().value_or(Line()).isSubscription);
        }
        shown.runnerName = link() == nullptr ? QString() : link()->name();
        shown.folder = sessionFolder();
    }
    if (shown != m_shown) {
        m_shown = std::move(shown);
        emit optionsChanged();
    }
    emit textChanged();
}

bool Composer::isHeld() const {
    return m_follower != nullptr && m_follower->state() == SessionState::HeldByTerminal;
}

QString Composer::suggestion() const {
    if (m_follower == nullptr || !isEmpty() || !m_attachments.isEmpty() || isHeld()) {
        return {};
    }
    const QString& suggested = m_follower->info().suggestion;
    return suggested == m_dismissedSuggestion ? QString() : suggested;
}

QString Composer::commandHint() const {
    // A completed command is its name and one space, on the prompt's only line.
    const QTextDocument& document = m_prompt.document();
    constexpr int longest = 200;
    if (document.blockCount() != 1 || document.characterCount() > longest) {
        return {};
    }
    const QString text = m_prompt.text();
    if (!text.startsWith(u'/') || text.indexOf(u' ') != text.size() - 1) {
        return {};
    }
    const QList<SessionCommand> offered = commands();
    const auto found = std::ranges::find(offered, text.sliced(1, text.size() - 2), &SessionCommand::name);
    return found == offered.end() ? QString() : found->hint;
}

QString Composer::placeholder() const {
    return isHeld() ? tr("A terminal has this session open") : tr("Message the agent");
}

bool Composer::canSend() const {
    if (isHeld() || m_isSending || (m_follower == nullptr && (m_draft == nullptr || !m_draft->canStart()))) {
        return false;
    }
    return !m_attachments.isEmpty() || m_prompt.hasPrompt();
}

bool Composer::stops() const {
    return isTurnRunning() && isEmpty() && m_attachments.isEmpty();
}

QString Composer::sendHelp() const {
    if (const QString note = setAsideNote(); !note.isEmpty()) {
        return note;
    }
    if (!isTurnRunning()) {
        return tr("Send the prompt (Return)");
    }
    const std::optional<Line> current = line();
    return current && current->canSteer
               ? tr("Send it now, and %1 reads it at its next step (Return), or stop the turn and send (Alt+Return)").arg(current->name)
               : tr("Send after the turn ends (Return), or stop it and send (Alt+Return)");
}

QString Composer::setAsideNote() const {
    if (m_follower == nullptr || m_follower->waiting().isEmpty()) {
        return {};
    }
    qsizetype forms = 0;
    qsizetype questions = 0;
    for (const PersonRequest& request : m_follower->waiting()) {
        if (request.kind == PersonRequest::Kind::Form) {
            ++forms;
            questions += FormQuestion::all(request.request).size();
        }
    }
    const qsizetype permissions = m_follower->waiting().size() - forms;
    const bool steers = line().value_or(Line()).canSteer;
    const QString goes = steers ? tr("sends your message instead") : tr("sends your message once the turn ends");
    if (permissions == 0) {
        return (questions == 1 ? tr("Sending skips the question and %1.") : tr("Sending skips the questions and %1.")).arg(goes);
    }
    if (forms == 0) {
        return (permissions == 1 ? tr("Sending denies this request and %1.") : tr("Sending denies these requests and %1.")).arg(goes);
    }
    return tr("Sending skips the questions, denies the requests, and %1.").arg(goes);
}

QString Composer::queuedNote() const {
    const int queued = m_follower == nullptr ? 0 : m_follower->queued();
    if (queued == 0) {
        return {};
    }
    return queued == 1 ? tr("1 prompt waits for the turn to end") : tr("%1 prompts wait for the turn to end").arg(queued);
}

bool Composer::handle(Key key) {
    if (!m_completer.items().isEmpty()) {
        switch (key) {
        case Key::Up:
            m_completer.moveSelection(-1);
            return true;
        case Key::Down:
            m_completer.moveSelection(1);
            return true;
        case Key::Send:
        case Key::Tab:
            m_completer.complete(m_completer.selected());
            return true;
        case Key::Escape:
            m_completer.dismiss();
            return true;
        case Key::SendStopping:
        case Key::Right:
            return false;
        }
    }
    if (!suggestion().isEmpty() && (key == Key::Tab || key == Key::Right)) {
        takeSuggestion();
        return true;
    }
    switch (key) {
    case Key::Send:
        if (m_prompt.isInFence()) {
            return false;
        }
        send();
        return true;
    case Key::SendStopping:
        if (!isTurnRunning() || !canSend()) {
            return false;
        }
        send(true);
        return true;
    case Key::Escape:
        if (!suggestion().isEmpty()) {
            m_dismissedSuggestion = suggestion();
            emit textChanged();
            return true;
        }
        if (!stops()) {
            return false;
        }
        stopTurn();
        return true;
    case Key::Up:
    case Key::Down:
    case Key::Right:
    case Key::Tab:
        break;
    }
    return false;
}

void Composer::takeSuggestion() {
    if (const QString suggested = suggestion(); !suggested.isEmpty()) {
        m_prompt.replace(0, 0, suggested);
    }
}

void Composer::choose(const QString& configId, const QString& value) {
    for (const OptionMenu& menu : {m_shown.mode, m_shown.model, m_shown.effort}) {
        if (!menu.isOffered() || menu.configId != configId || menu.current == value) {
            continue;
        }
        OptionChange change{.configId = configId, .value = value, .byPerson = false};
        if (!line().value_or(Line()).oversight.isLoweredBy(change, menu.current)) {
            apply(change);
            return;
        }
        change.byPerson = true;
        m_confirming = change;
        emit confirmationNeeded(tr("Switch to %1?").arg(menu.nameOf(value)), menu.warning(value),
                                tr("Switch to %1").arg(menu.nameOf(value)));
        return;
    }
}

void Composer::confirmChoice() {
    if (const std::optional<OptionChange> change = std::exchange(m_confirming, std::nullopt)) {
        apply(*change);
    }
}

void Composer::apply(const OptionChange& change) {
    if (m_follower != nullptr && m_follower->isOpenInLine()) {
        applyNow(change);
        return;
    }
    if (m_draft != nullptr) {
        m_draft->hold(change);
        return;
    }
    OptionChange::hold(m_held, change);
    update();
}

QCoro::Task<> Composer::applyNow(OptionChange change) {
    const QPointer<Composer> self = this;
    m_failure.clear();
    const std::optional<Failure> failure = co_await SessionSending::change(m_follower, change);
    if (failure && !self.isNull()) {
        m_failure = describeFailure(*failure);
        emit textChanged();
    }
}

void Composer::stopTurn() {
    if (isTurnRunning()) {
        stop();
    }
}

QCoro::Task<> Composer::stop() {
    const QPointer<Composer> self = this;
    const std::optional<Failure> failure = co_await SessionSending::stopTurn(m_follower);
    if (failure && !self.isNull()) {
        m_failure = describeFailure(*failure);
        emit textChanged();
    }
}

void Composer::send(bool stoppingTurn) {
    if (canSend()) {
        submit({.text = m_prompt.text().trimmed(),
                .attachments = m_attachments,
                .waiting = m_follower == nullptr ? QList<PersonRequest>() : m_follower->waiting(),
                .stopsTurn = stoppingTurn,
                .isFromBox = true});
    }
}

void Composer::run(const QString& command) {
    if (!isHeld() && !m_isSending) {
        submit({.text = u'/' + command, .attachments = {}, .waiting = {}});
    }
}

QCoro::Task<> Composer::submit(Submission submission) {
    const QPointer<Composer> self = this;
    m_dismissedSuggestion = m_follower == nullptr ? QString() : m_follower->info().suggestion;
    m_isSending = true;
    m_failure.clear();
    emit textChanged();
    emit sending();
    const std::optional<Failure> failure = co_await deliver(submission);
    if (self.isNull()) {
        co_return;
    }
    m_isSending = false;
    if (!failure) {
        finish(submission);
    } else if (!failure->isRefusal(ErrorCode::loginRequired) &&
               !std::ranges::any_of(m_attachments, [](const PromptAttachment* each) { return !each->failure().isEmpty(); })) {
        // The bar offers the login, and a refused attachment shows why in its chip.
        m_failure = describeFailure(*failure);
    }
    update();
}

QCoro::Task<std::optional<Failure>> Composer::deliver(Submission submission) {
    const QPointer<Composer> self = this;
    QPointer<SessionFollower> follower = m_follower;
    const std::optional<Line> current = line();
    const QString sendingFolder = sessionFolder();
    // Kept while the prompt stays as it is, so trying again can't send it twice.
    if (submission.isFromBox && m_promptKey.isEmpty()) {
        m_promptKey = QUuid::createUuid().toString(QUuid::WithoutBraces);
    }
    const QString key = submission.isFromBox ? m_promptKey : QUuid::createUuid().toString(QUuid::WithoutBraces);
    const QSet<QString> mentions = m_completer.mentions();
    const QList<OptionChange> changes = m_draft == nullptr ? m_held : m_draft->held();
    if (follower.isNull()) {
        const QPointer<SessionDraft> draft = m_draft;
        const Outcome<SessionFollower*> started = co_await draft->startSession();
        if (!started.succeeded()) {
            co_return started.failure();
        }
        follower = started.value();
    }
    if (self.isNull()) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    SessionSending::Prompt prompt{.content = submission.text.isEmpty() ? QJsonArray()
                                                                       : MentionedPrompt::blocks(submission.text, mentions, sendingFolder),
                                  .attachments = {},
                                  .changes = changes,
                                  .byPerson = current && current->needsPersonToSend(submission.text),
                                  .key = key,
                                  .stopsTurn = submission.stopsTurn};
    for (PromptAttachment* attachment : std::as_const(submission.attachments)) {
        prompt.attachments.append(attachment);
    }
    const std::optional<Failure> failure = co_await SessionSending::prompt(follower, prompt);
    if (!failure && !submission.waiting.isEmpty()) {
        co_await SessionSending::setAside(follower, submission.waiting);
    }
    if (!failure && !self.isNull()) {
        if (m_draft != nullptr) {
            m_draft->forgetHeld(changes);
        }
        m_held.removeIf([&changes](const OptionChange& held) { return changes.contains(held); });
    }
    co_return failure;
}

void Composer::finish(const Submission& submission) {
    if (submission.isFromBox) {
        for (PromptAttachment* sent : submission.attachments) {
            remove(sent);
        }
        // What was typed while it was on its way stays.
        if (m_prompt.text().trimmed() == submission.text) {
            m_prompt.clear();
            m_completer.sent();
        }
        m_promptKey.clear();
    }
    if (m_draft != nullptr) {
        m_draft->sent();
    }
}

bool Composer::canPasteAttachment() {
    const QMimeData* copied = QGuiApplication::clipboard()->mimeData();
    return copied != nullptr && PromptAttachment::canRead(*copied);
}

bool Composer::paste() {
    const QMimeData* copied = QGuiApplication::clipboard()->mimeData();
    if (copied == nullptr) {
        return false;
    }
    const QList<PromptAttachment*> found = PromptAttachment::reading(*copied, this);
    add(found);
    return !found.isEmpty();
}

void Composer::add(const QList<PromptAttachment*>& attachments) {
    if (!attachments.isEmpty()) {
        m_attachments.append(attachments);
        m_promptKey.clear();
        emit attachmentsChanged();
        emit textChanged();
    }
}

void Composer::attach(const QList<QUrl>& files) {
    QMimeData dropped;
    dropped.setUrls(files);
    add(PromptAttachment::reading(dropped, this));
}

void Composer::chooseFiles(QWindow* window) {
    askForFiles(window);
}

QCoro::Task<> Composer::askForFiles(QPointer<QWindow> window) {
    const QPointer<Composer> self = this;
    const PortalFileChooser::Request request{
        .title = tr("Attach Files"), .acceptLabel = tr("Attach"), .multiple = true, .currentFolder = {}};
    const QStringList paths = co_await PortalFileChooser::open(request, window);
    if (self.isNull()) {
        co_return;
    }
    QList<QUrl> files;
    for (const QString& path : paths) {
        files.append(QUrl::fromLocalFile(path));
    }
    attach(files);
}

void Composer::remove(PromptAttachment* attachment) {
    if (m_attachments.removeAll(attachment) > 0) {
        m_promptKey.clear();
        emit attachmentsChanged();
        // Once its chip has gone, whose bindings read it until then.
        QTimer::singleShot(0, attachment, &QObject::deleteLater);
        emit textChanged();
    }
}

void Composer::open(PromptAttachment* attachment) {
    if (TranscriptImages::draws(attachment->mimeType())) {
        const bool isShown = attachment->path().isEmpty() ? m_quickLook.show(attachment->data(), attachment->name())
                                                          : !m_quickLook.showFile(attachment->path()).has_value();
        if (isShown) {
            return;
        }
    }
    const QString file = attachment->path().isEmpty() ? m_downloads.keep(attachment->name(), attachment->data()) : attachment->path();
    if (!file.isEmpty()) {
        QDesktopServices::openUrl(QUrl::fromLocalFile(file));
    }
}

void Composer::insertPaths(const QList<QUrl>& files, int selectionStart, int selectionEnd) {
    QString paths;
    for (const QUrl& file : files) {
        const QString path = file.toLocalFile();
        const bool hasSpaces = std::ranges::any_of(path, [](QChar each) { return each.isSpace(); });
        paths += (hasSpaces ? u'"' + path + u'"' : path) + u' ';
    }
    m_prompt.insert(selectionStart, selectionEnd, paths);
}

void Composer::format(int style, int selectionStart, int selectionEnd) {
    m_prompt.format(static_cast<MarkdownFormatting::Style>(style), selectionStart, selectionEnd);
}
