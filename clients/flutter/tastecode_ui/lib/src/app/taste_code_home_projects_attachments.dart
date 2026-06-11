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

  Future<void> _toggleVoiceRecording() async {
    if (_voiceTranscribing || !mounted) {
      return;
    }
    if (_voiceRecording) {
      await _stopVoiceRecordingAndTranscribe();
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
        _status = 'recording voice — tap mic to stop';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = false;
        _status = 'voice recording failed';
        _messages.add(ChatMessage.assistant('Voice recording failed: $error'));
      });
    }
  }

  Future<void> _stopVoiceRecordingAndTranscribe() async {
    String? path;
    try {
      _setHomeState(() {
        _voiceRecording = false;
        _voiceTranscribing = true;
        _status = 'stopping voice recording';
      });
      path = await _voiceRecorder.stop();
      if (path == null || path.trim().isEmpty) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          _voiceTranscribing = false;
          _status = 'no voice recording captured';
        });
        return;
      }
      _setHomeState(() {
        _status = 'transcribing voice';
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
      final transcription = await _api.transcribeVoiceFile(file);
      if (!mounted) {
        return;
      }
      _applyVoiceTranscript(transcription.text.trim());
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
        _status = 'voice transcription failed';
        _messages.add(ChatMessage.assistant(
          'Voice transcription failed. Start a compatible Whisper transcription service, set TASTECODE_WHISPER_MLX_URL, and try again.\n\n$error',
        ));
      });
    }
  }

  void _applyVoiceTranscript(String transcript) {
    _setHomeState(() {
      _voiceTranscribing = false;
      if (transcript.isEmpty) {
        _status = 'no speech detected';
        _messages.add(ChatMessage.assistant(
          'No speech was detected in the microphone recording.',
        ));
        return;
      }
      final existing = _inputController.text.trim();
      _inputController.text =
          existing.isEmpty ? transcript : '$existing\n$transcript';
      _inputController.selection = TextSelection.collapsed(
        offset: _inputController.text.length,
      );
      _status = 'voice transcribed';
    });
    _focusNode.requestFocus();
  }

  Future<void> _addAttachmentFiles(Iterable<XFile> files) async {
    await _addAttachmentPaths(files.map((file) => file.path));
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

  Future<void> _addAttachmentPaths(Iterable<String> paths) async {
    final next = <ChatAttachment>[
      ..._pendingAttachments,
    ];
    final seen = next.map((item) => item.path).toSet();
    for (final rawPath in paths) {
      final path = rawPath.trim();
      if (path.isEmpty) {
        continue;
      }
      try {
        final root = await _ensureUploadRoot();
        final attachment = await createTemporaryChatAttachmentFromPath(
          path,
          uploadRoot: root.path,
        );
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
            ChatMessage.assistant(
                'Upload failed for ${basenamePath(path)}: $error'),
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
