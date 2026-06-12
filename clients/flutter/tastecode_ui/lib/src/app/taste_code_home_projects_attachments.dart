// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeProjectsAttachments on _TasteCodeHomeState {
  void _toggleProjectHistory(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty) {
      return;
    }
    final opening = !_expandedProjectPaths.contains(path);
    _setHomeState(() {
      if (opening) {
        _expandedProjectPaths.add(path);
      } else {
        _expandedProjectPaths.remove(path);
      }
    });
    if (opening) {
      unawaited(_loadProjectChatHistoryForWorkspace(path));
    }
  }

  Future<void> _openAddProjectDialog() async {
    final project = await showDialog<SidebarProject>(
      context: context,
      builder: (context) => _AddProjectDialog(
        validateLocalPath: _api.pairingToken.trim().isEmpty,
      ),
    );
    if (project == null || project.path.trim().isEmpty || !mounted) {
      return;
    }
    final normalizedProject = SidebarProject(
      name: project.name,
      path: normalizeWorkspacePath(project.path),
    );
    _setHomeState(() {
      _status = 'saving project';
    });
    RuntimeWorkspaceList workspaceList;
    try {
      workspaceList = await _api.addWorkspace(
        name: normalizedProject.name,
        path: normalizedProject.path,
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      if (!isWorkspaceRegistryUnavailable(error)) {
        _setHomeState(() {
          _status = 'project add failed';
          _messages.add(ChatMessage.assistant('Add project failed: $error'));
        });
        return;
      }
      final fallbackWorkspace = RuntimeWorkspaceEntry(
        name: normalizedProject.name,
        path: normalizedProject.path,
      );
      workspaceList = RuntimeWorkspaceList(
        workspace: fallbackWorkspace,
        workspaces: [
          fallbackWorkspace,
          for (final item in _extraProjects)
            if (!sameWorkspacePath(item.path, normalizedProject.path))
              RuntimeWorkspaceEntry(name: item.name, path: item.path),
        ],
      );
    }
    if (!mounted) {
      return;
    }
    final savedProjects = sidebarProjectsFromRuntimeWorkspaces(
      workspaceList.workspaces,
    );
    final mergedSavedProjects = _mergeSidebarProjectLists(
      savedProjects,
      _extraProjects,
    );
    final selectedProject = workspaceList.workspace == null
        ? normalizedProject
        : SidebarProject(
            name: workspaceList.workspace!.name,
            path: normalizeWorkspacePath(workspaceList.workspace!.path),
          );
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _extraProjects = mergedSavedProjects;
      _activeWorkspacePath = selectedProject.path;
      _expandedProjectPaths
        ..clear()
        ..add(normalizeWorkspacePath(selectedProject.path));
      _workspaceTodos = const [];
      _resetRightPanelTabsForWorkspace();
      _diff = null;
      _gitStatus = null;
      _projectSuperpower = const ProjectSuperpowerState.inactive();
      _superpowerTabOpen = false;
      if (_reviewMode == ReviewPanelMode.superpower) {
        _selectFirstOpenRightPanelTab();
      }
      _superpowerConnected = false;
      _status = 'project opened';
      _ensureLocalChat(activate: true);
    });
    unawaited(_persistSidebarProjects(mergedSavedProjects));
    unawaited(_loadWorkspacePanels());
    unawaited(_hydrateWorkforceSnapshotForWorkspace(selectedProject.path));
    _focusNode.requestFocus();
  }

  void _closeSidebarProject(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty) {
      return;
    }
    final remainingProjects = _mergeSidebarProjectLists(
      _extraProjects.where((item) => !sameWorkspacePath(item.path, path)),
      const <SidebarProject>[],
    );
    final closingActive = sameWorkspacePath(path, _workspacePath);
    _setHomeState(() {
      _extraProjects = remainingProjects;
      _expandedProjectPaths.remove(path);
      _chatHistoryByWorkspace.remove(path);
      _chatHistoryLoadingWorkspaces.remove(path);
      if (closingActive) {
        _pluginsPageVisible = false;
        _providerManagerPageVisible = false;
        _activeWorkspacePath = '';
        _workspaceTodos = const [];
        _resetRightPanelTabsForWorkspace();
        _diff = null;
        _gitStatus = null;
        _projectSuperpower = const ProjectSuperpowerState.inactive();
        _superpowerTabOpen = false;
        if (_reviewMode == ReviewPanelMode.superpower) {
          _selectFirstOpenRightPanelTab();
        }
        _superpowerConnected = false;
        _ensureLocalChat(activate: true);
      }
      _status = closingActive ? 'project closed' : 'project removed';
    });
    unawaited(_persistSidebarProjects(remainingProjects));
    unawaited(_removeWorkspaceFromRegistry(path, remainingProjects));
    if (closingActive) {
      unawaited(_loadWorkspacePanels());
    }
    _focusNode.requestFocus();
  }

  Future<void> _removeWorkspaceFromRegistry(
    String path,
    List<SidebarProject> fallbackProjects,
  ) async {
    try {
      final workspaceList = await _api.removeWorkspace(path: path);
      if (!mounted) {
        return;
      }
      final savedProjects = sidebarProjectsFromRuntimeWorkspaces(
        workspaceList.workspaces,
      );
      _setHomeState(() {
        _extraProjects = _mergeSidebarProjectLists(
          savedProjects,
          _extraProjects.where((item) => !sameWorkspacePath(item.path, path)),
        );
      });
      unawaited(_persistSidebarProjects(_extraProjects));
    } catch (_) {
      // Older runtimes may not support deleting workspaces yet; keep the
      // project closed locally and rely on preferences for this UI session.
      unawaited(_persistSidebarProjects(fallbackProjects));
    }
  }

  void _openSidebarProject(SidebarProject project) {
    final path = normalizeWorkspacePath(project.path);
    if (sameWorkspacePath(path, _workspacePath)) {
      _toggleProjectHistory(project);
      return;
    }
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _activeWorkspacePath = path;
      _expandedProjectPaths
        ..clear()
        ..add(path);
      _workspaceTodos = const [];
      _resetRightPanelTabsForWorkspace();
      _diff = null;
      _gitStatus = null;
      _projectSuperpower = const ProjectSuperpowerState.inactive();
      _superpowerTabOpen = false;
      if (_reviewMode == ReviewPanelMode.superpower) {
        _selectFirstOpenRightPanelTab();
      }
      _superpowerConnected = false;
      _status = 'workspace selected';
      _ensureLocalChat(activate: true);
    });
    unawaited(_loadWorkspacePanels());
    unawaited(_hydrateWorkforceSnapshotForWorkspace(path));
    _focusNode.requestFocus();
  }

  Future<void> _revealSidebarProject(SidebarProject project) async {
    final path = project.path.trim();
    if (path.isEmpty) {
      _setHomeState(() {
        _status = 'project path missing';
      });
      return;
    }
    if (kIsWeb) {
      _setHomeState(() {
        _status = 'reveal unavailable on web';
        _messages.add(ChatMessage.assistant(
          'Opening local project folders is unavailable in the web app.',
        ));
      });
      return;
    }
    _setHomeState(() {
      _status = io.Platform.isMacOS ? 'opening finder' : 'opening folder';
    });
    try {
      if (!await io.Directory(path).exists()) {
        throw Exception('folder does not exist: $path');
      }
      final command = io.Platform.isMacOS
          ? '/usr/bin/open'
          : io.Platform.isWindows
              ? 'explorer'
              : 'xdg-open';
      final result = await io.Process.run(command, [path]);
      if (!mounted) {
        return;
      }
      if (result.exitCode != 0) {
        final stderr = result.stderr.toString().trim();
        throw Exception(
            stderr.isEmpty ? 'open exited ${result.exitCode}' : stderr);
      }
      _setHomeState(() {
        _status = io.Platform.isMacOS ? 'finder opened' : 'folder opened';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'open folder failed';
        _messages
            .add(ChatMessage.assistant('Open project folder failed: $error'));
      });
    }
  }

  Future<void> _openPluginsPage() async {
    _setHomeState(() {
      _pluginsPageVisible = true;
      _providerManagerPageVisible = false;
      _status = 'plugins';
    });
  }

  void _openProviderManagerPage() {
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = true;
      _status = 'provider manager';
    });
  }

  Future<void> _pickAttachments() async {
    if (!mounted) {
      return;
    }
    _setHomeState(() {
      _status = 'selecting files';
    });
    try {
      final files = await openFiles();
      if (files.isEmpty) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          _status = _pendingAttachments.isEmpty
              ? 'ready'
              : '${_pendingAttachments.length} attached';
        });
        return;
      }
      unawaited(_addAttachmentFiles(files));
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'file picker failed';
        _messages.add(ChatMessage.assistant('File picker failed: $error'));
      });
    }
  }

  String _formatVoiceRecordingElapsed() {
    final startedAt = _voiceRecordingStartedAt;
    if (startedAt == null) {
      return '0:00';
    }
    final elapsed = DateTime.now().difference(startedAt);
    final minutes = elapsed.inMinutes;
    final seconds = elapsed.inSeconds.remainder(60).toString().padLeft(2, '0');
    return '$minutes:$seconds';
  }

  void _startVoiceComposerTimer() {
    _voiceRecordingTimer?.cancel();
    _voiceRecordingTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (!mounted || !_voiceRecording) {
        return;
      }
      _setHomeState(() {
        _voiceComposerStatus = _voiceInputMode == VoiceInputMode.record
            ? 'Recording audio ${_formatVoiceRecordingElapsed()} — tap mic to attach and send'
            : 'Listening ${_formatVoiceRecordingElapsed()} — tap mic to transcribe into composer';
      });
    });
  }

  void _clearVoiceComposerStatus() {
    _voiceRecordingTimer?.cancel();
    _voiceRecordingTimer = null;
    _voiceRecordingStartedAt = null;
    _voiceComposerStatus = '';
  }

  void _setVoiceInputMode(VoiceInputMode mode) {
    if (_voiceRecording || _voiceTranscribing || _voiceInputMode == mode) {
      return;
    }
    _setHomeState(() {
      _voiceInputMode = mode;
      _status = mode == VoiceInputMode.record
          ? 'record mode: microphone sends audio to chat'
          : 'voice mode: microphone transcribes into composer';
    });
  }

  Future<void> _toggleVoiceRecording() async {
    if (_voiceTranscribing || !mounted) {
      return;
    }
    if (_voiceRecording) {
      await _stopVoiceRecordingAndHandleAudio();
      return;
    }
    await _startVoiceRecording();
  }

  Future<void> _startVoiceRecording() async {
    try {
      final allowed = await _voiceRecorder.hasPermission();
      if (!allowed) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          _status = 'microphone permission denied';
          _messages.add(ChatMessage.assistant(
            'Microphone permission is required to record speech for TasteCode voice input.',
          ));
        });
        return;
      }
      if (kIsWeb) {
        await _voiceRecorder.start(
          const RecordConfig(
            encoder: AudioEncoder.opus,
            bitRate: 128000,
            sampleRate: 16000,
            numChannels: 1,
            echoCancel: true,
            noiseSuppress: true,
          ),
          path: 'tastecode_voice.webm',
        );
      } else {
        final root = await _ensureUploadRoot();
        final path =
            '${root.path}/tastecode_voice_${DateTime.now().microsecondsSinceEpoch}.m4a';
        await _voiceRecorder.start(
          const RecordConfig(
            encoder: AudioEncoder.aacLc,
            bitRate: 128000,
            sampleRate: 16000,
            numChannels: 1,
          ),
          path: path,
        );
      }
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _voiceRecording = true;
        _voiceRecordingStartedAt = DateTime.now();
        _voiceComposerStatus = _voiceInputMode == VoiceInputMode.record
            ? 'Recording audio 0:00 — tap mic to attach and send'
            : 'Listening 0:00 — tap mic to transcribe into composer';
        _status = _voiceInputMode == VoiceInputMode.record
            ? 'recording audio — tap mic to send'
            : 'recording voice — tap mic to transcribe';
      });
      _startVoiceComposerTimer();
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = false;
        _clearVoiceComposerStatus();
        _status = 'voice recording failed';
        _messages.add(ChatMessage.assistant('Voice recording failed: $error'));
      });
    }
  }

  Future<void> _stopVoiceRecordingAndHandleAudio() async {
    String? path;
    try {
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = true;
        _voiceRecordingTimer?.cancel();
        _voiceRecordingTimer = null;
        _voiceComposerStatus = _voiceInputMode == VoiceInputMode.record
            ? 'Preparing recorded audio…'
            : 'Transcribing voice into composer…';
        _status = 'stopping voice recording';
      });
      path = await _voiceRecorder.stop();
      if (path == null || path.trim().isEmpty) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          _voiceTranscribing = false;
          _clearVoiceComposerStatus();
          _status = 'no voice recording captured';
        });
        return;
      }
      _setHomeState(() {
        _status = _voiceInputMode == VoiceInputMode.record
            ? 'sending voice audio'
            : 'preparing voice transcription';
      });
      final file = kIsWeb
          ? XFile.fromData(
              await readWebAudioBlobUrl(path),
              mimeType: 'audio/webm',
              name:
                  'tastecode_voice_${DateTime.now().microsecondsSinceEpoch}.webm',
            )
          : XFile(path);
      if (kIsWeb) {
        revokeWebAudioBlobUrl(path);
      }
      if (_pendingPronunciationMcpPrompt.trim().isNotEmpty) {
        await _submitPronunciationMcpRecording(file);
        return;
      }

      if (_voiceInputMode == VoiceInputMode.record) {
        await _submitVoiceRecordingAsAudio(file);
      } else {
        await _submitVoiceRecordingAsComposerText(file);
      }
    } catch (error) {
      if (kIsWeb && path != null && path.trim().isNotEmpty) {
        revokeWebAudioBlobUrl(path);
      }
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = false;
        _clearVoiceComposerStatus();
        _status = 'voice audio send failed';
        _messages.add(ChatMessage.assistant(
          _voiceAudioSendFailureMessage(error),
        ));
      });
    }
  }

  Future<void> _submitVoiceRecordingAsComposerText(XFile file) async {
    _setHomeState(() {
      _voiceComposerStatus = 'Transcribing voice into composer…';
      _status = 'transcribing voice audio';
    });
    final transcription = await _api.transcribeVoiceFile(file);
    final transcript = transcription.text.trim();
    if (transcript.isEmpty) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _voiceTranscribing = false;
        _clearVoiceComposerStatus();
        _status = 'no speech detected';
        _messages.add(ChatMessage.assistant(
          'I could not detect speech in that recording. Please try again and speak clearly near the microphone.',
        ));
      });
      return;
    }

    final currentValue = _inputController.value;
    final existingInput = currentValue.text;
    final trimmedExisting = existingInput.trim();
    final nextInput = trimmedExisting.isEmpty
        ? transcript
        : '$trimmedExisting\n\n$transcript';
    if (!mounted) {
      return;
    }
    _inputController.text = nextInput;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    _setHomeState(() {
      _voiceTranscribing = false;
      _voiceRecordingStartedAt = null;
      _voiceRecordingTimer?.cancel();
      _voiceRecordingTimer = null;
      _voiceComposerStatus =
          'Voice transcript added to composer — review or press send';
      _status = 'voice transcript ready';
    });
    _focusNode.requestFocus();
  }

  Future<void> _submitVoiceRecordingAsAudio(XFile file) async {
    _setHomeState(() {
      _voiceComposerStatus = 'Attaching recorded audio…';
      _status = 'attaching voice audio';
    });
    await _addAttachmentFiles([file]);
    if (!mounted) {
      return;
    }
    _setHomeState(() {
      _voiceTranscribing = false;
      _clearVoiceComposerStatus();
      _status = 'sending voice audio';
    });
    await _sendCurrentInput();
  }

  String _voiceAudioSendFailureMessage(Object error) {
    if (error is TasteCodeApiException) {
      final message = error.userMessage.trim();
      final suggestion = error.suggestion.trim();
      return [
        'Voice audio send failed.',
        if (message.isNotEmpty) message,
        if (suggestion.isNotEmpty) suggestion,
      ].join('\n\n');
    }
    return 'Voice audio send failed. $error';
  }

  Future<void> _submitPronunciationMcpRecording(XFile file) async {
    final originalPrompt = _pendingPronunciationMcpPrompt.trim();
    _pendingPronunciationMcpPrompt = '';
    if (originalPrompt.isEmpty) {
      _setHomeState(() {
        _voiceTranscribing = false;
        _clearVoiceComposerStatus();
        _status = 'ready';
      });
      return;
    }
    try {
      _setHomeState(() {
        _status = 'preparing pronunciation check';
      });
      final attachment = kIsWeb
          ? await _createVoiceUploadAttachment(file)
          : await createTemporaryChatAttachmentFromPath(
              file.path,
              uploadRoot: (await _ensureUploadRoot()).path,
            );
      if (!mounted) {
        unawaited(deleteTemporaryChatAttachments([attachment]));
        return;
      }
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = false;
        _clearVoiceComposerStatus();
        _status = 'checking pronunciation';
      });
      await _queueInputForActiveChat(
        input: composePromptWithAttachments(
          pronunciationMcpPromptForRecording(
            originalPrompt,
            audioPath: attachment.path,
          ),
          [attachment],
        ),
        displayText: 'Check pronunciation with pronunciation-mcp recording',
        attachments: [attachment],
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = false;
        _clearVoiceComposerStatus();
        _status = 'pronunciation recording failed';
        _messages.add(ChatMessage.assistant(
          'Could not prepare the pronunciation-mcp recording: $error',
        ));
      });
    }
  }

  Future<ChatAttachment> _createVoiceUploadAttachment(XFile file) async {
    final upload = await _api.uploadVoiceFile(file);
    if (upload.path.trim().isEmpty) {
      throw StateError('Runtime did not return an uploaded recording path');
    }
    final name = firstNonEmpty([
      upload.name,
      file.name,
      basenamePath(upload.path),
      'recording.webm',
    ]);
    return ChatAttachment(
      path: upload.path,
      name: name,
      isImage: false,
      temporary: true,
      previewPath: file.path,
    );
  }

  void _requestPronunciationMcpRecording(String prompt) {
    _setHomeState(() {
      _pendingPronunciationMcpPrompt = prompt.trim();
      _status = 'pronunciation-mcp needs voice recording';
      _messages.add(ChatMessage.assistant(
        'pronunciation-mcp needs your voice sample. Click the microphone / Record button in the chat composer, speak the phrase you want checked, then click it again to stop. I will send the recording to pronunciation_check and return the pronunciation score and feedback.',
      ));
    });
    _focusNode.requestFocus();
  }

  Future<void> _pasteClipboardImage() async {
    final image = await readClipboardImagePayload();
    if (image == null) {
      return;
    }
    await _addAttachmentFiles([image.toXFile()]);
    if (mounted) {
      showTasteCodeToast(context, 'Pasted clipboard image');
    }
  }

  Future<void> _addAttachmentFiles(Iterable<XFile> files) async {
    final next = <ChatAttachment>[
      ..._pendingAttachments,
    ];
    final seen = next.map((item) => item.path).toSet();
    for (final file in files) {
      final label = firstNonEmpty([
        file.name.trim(),
        basenamePath(file.path),
        'attachment',
      ]);
      try {
        final ChatAttachment attachment;
        if (kIsWeb) {
          final upload = await _api.uploadAttachmentFile(file);
          if (upload.path.trim().isEmpty) {
            throw StateError('Runtime did not return an uploaded file path');
          }
          final name = firstNonEmpty([
            upload.name,
            file.name,
            basenamePath(upload.path),
            label,
          ]);
          attachment = ChatAttachment(
            path: upload.path,
            name: name,
            isImage:
                isImageAttachmentPath(name) || isImageAttachmentPath(file.name),
            temporary: true,
            previewPath: file.path,
          );
        } else {
          final root = await _ensureUploadRoot();
          attachment = await createTemporaryChatAttachmentFromXFile(
            file,
            uploadRoot: root.path,
          );
        }
        if (seen.add(attachment.path)) {
          next.add(attachment);
        } else {
          unawaited(deleteTemporaryChatAttachments([attachment]));
        }
      } catch (error) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          _status = 'upload failed';
          _messages.add(
            ChatMessage.assistant('Upload failed for $label: $error'),
          );
        });
      }
    }
    if (!mounted) {
      return;
    }
    _setHomeState(() {
      _pendingAttachments = next;
      _attachmentDropActive = false;
      if (next.isNotEmpty) {
        _status = '${next.length} attached';
      }
    });
  }

  Future<io.Directory> _ensureUploadRoot() async {
    if (kIsWeb) {
      throw UnsupportedError(
          'Uploading local file paths is unavailable on web');
    }
    final existing = _uploadRoot;
    if (existing != null && await existing.exists()) {
      return existing;
    }
    final created = await io.Directory.systemTemp.createTemp(
      'tastecode_ui_uploads_',
    );
    _uploadRoot = created;
    return created;
  }

  void _removeAttachment(ChatAttachment attachment) {
    _setHomeState(() {
      _pendingAttachments = [
        for (final item in _pendingAttachments)
          if (item.path != attachment.path) item,
      ];
      _status = _pendingAttachments.isEmpty
          ? 'ready'
          : '${_pendingAttachments.length} attached';
    });
    unawaited(deleteTemporaryChatAttachments([attachment]));
  }

  void _removeQueuedInput(QueuedChatInput queued) {
    _setHomeState(() {
      _queuedInputs = [
        for (final item in _queuedInputs)
          if (item.id != queued.id) item,
      ];
      if (_queuedInputs.isEmpty && !_busy) {
        _status = 'ready';
      } else if (_queuedInputs.isNotEmpty) {
        _status = '${_queuedInputs.length} queued';
      }
    });
    unawaited(deleteTemporaryChatAttachments(queued.attachments));
  }

  void _setAttachmentDropActive(bool active) {
    if (_attachmentDropActive == active) {
      return;
    }
    _setHomeState(() {
      _attachmentDropActive = active;
    });
  }
}
