#include "Pairing/AddRunnerForm.h"

#include "Pairing/QRCode.h"
#include "Runners/FailureText.h"
#include "Shared/PortalFileChooser.h"

#include <QImage>

void AddRunnerForm::setCode(const QString& code) {
    if (code == m_code) {
        return;
    }
    m_code = code;
    emit codeChanged();
}

void AddRunnerForm::pair(const QString& password) {
    if (m_isPairing || m_runners.isNull()) {
        return;
    }
    const std::optional<PairingCode> code = PairingCode::read(m_code);
    if (!code) {
        setFailure(tr("That isn’t a Trestle pairing code."));
        return;
    }
    if (code->expiresAt <= QDateTime::currentDateTimeUtc()) {
        setFailure(tr("That code has expired. Open a new pairing window."));
        return;
    }
    if (password.isEmpty()) {
        setFailure(tr("Type your account password too."));
        return;
    }
    pairWith(*code, password);
}

QCoro::Task<> AddRunnerForm::pairWith(PairingCode code, QString password) {
    const QPointer<AddRunnerForm> self(this);
    m_isPairing = true;
    setFailure({});
    const Outcome<RunnerLink*> outcome = co_await m_runners->pair(code, password);
    if (self.isNull()) {
        co_return;
    }
    m_isPairing = false;
    if (!outcome.succeeded()) {
        setFailure(describeFailure(outcome.failure()));
        co_return;
    }
    emit changed();
    emit paired(outcome.value());
}

void AddRunnerForm::choosePicture(QWindow* window) {
    readPicture(window);
}

QCoro::Task<> AddRunnerForm::readPicture(QWindow* window) {
    const QPointer<AddRunnerForm> self(this);
    const PortalFileChooser::Request request{
        .title = tr("Choose a Picture of a Pairing Code"), .acceptLabel = tr("Read"), .currentFolder = {}};
    const QStringList chosen = co_await PortalFileChooser::open(request, window);
    if (self.isNull() || chosen.isEmpty()) {
        co_return;
    }
    const std::optional<QString> code = QRCode::read(QImage(chosen.constFirst()));
    if (!code) {
        setFailure(tr("That picture has no QR code Trestle can read."));
        co_return;
    }
    setCode(*code);
    setFailure({});
}

void AddRunnerForm::setFailure(const QString& failure) {
    m_failure = failure;
    emit changed();
}
