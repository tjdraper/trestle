#pragma once

class FileDownloads;
class QuickLook;
class RunnersStore;
class SessionSettings;

// What every session's tab shares with the others.
struct SessionContext {
    RunnersStore& runners;
    SessionSettings& settings;
    FileDownloads& downloads;
    QuickLook& quickLook;
};
