// Focused unit tests for the seq-aware chat message ordering added in
// runtime_chat_conversation.dart / runtime_project_chat_models.dart.
//
// These do not import the full app library (which has unrelated WIP compile
// errors), only the self-contained data models, so they run in isolation.
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/runtime_models.dart';

void main() {
  group('insertChatMessageInDisplayOrder', () {
    test('orders chronologically by startedAt even when seq disagrees', () {
      // Authoritative chronology (as hydrated from the backend with a real
      // timestamp) sorts by startedAt even when seq disagrees with it.
      final base = DateTime.utc(2024, 1, 1);
      final messages = <ChatMessage>[
        ChatMessage.user('first',
            seq: 1, startedAt: base, hasChronologyTimestamp: true),
        ChatMessage.assistant('second',
            seq: 2,
            startedAt: base.add(const Duration(seconds: 1)),
            hasChronologyTimestamp: true),
      ];
      // A message with seq=3 but the earliest startedAt sorts first by time.
      final early = ChatMessage.user(
        'earliest',
        startedAt: base.subtract(const Duration(seconds: 10)),
        seq: 3,
        hasChronologyTimestamp: true,
      );
      insertChatMessageInDisplayOrder(messages, early);
      expect(messages.map((m) => m.text), ['earliest', 'first', 'second']);
    });

    test('uses seq as tiebreaker when startedAt is equal', () {
      final base = DateTime.utc(2024, 1, 1);
      final messages = <ChatMessage>[
        ChatMessage.user('first', seq: 1, startedAt: base),
        ChatMessage.assistant('second', seq: 2, startedAt: base),
      ];
      // Equal startedAt: ordering falls back to seq ascending.
      final late = ChatMessage.user('third', seq: 3, startedAt: base);
      insertChatMessageInDisplayOrder(messages, late);
      expect(messages.map((m) => m.text), ['first', 'second', 'third']);
    });

    test('falls back to startedAt when seq is zero', () {
      final early = DateTime(2024, 1, 1);
      final late = DateTime(2024, 1, 2);
      final messages = <ChatMessage>[
        ChatMessage.user('old', startedAt: early),
      ];
      // seq defaults to 0 for both; ordering is timestamp-based.
      final newer = ChatMessage.assistant('new', startedAt: late);
      insertChatMessageInDisplayOrder(messages, newer);
      expect(messages.map((m) => m.text), ['old', 'new']);
    });

    test('append is O(1) for the newest message', () {
      final messages = <ChatMessage>[
        ChatMessage.user('a', seq: 1),
        ChatMessage.assistant('b', seq: 2),
        ChatMessage.user('c', seq: 3),
      ];
      final newest = ChatMessage.assistant('d', seq: 4);
      insertChatMessageInDisplayOrder(messages, newest);
      expect(messages.last.text, 'd');
      expect(messages.length, 4);
    });
    test('appends newly inserted equal-seq messages after existing rows', () {
      final messages = <ChatMessage>[
        ChatMessage.user('first task', seq: 1),
        ChatMessage.assistant('first activity', seq: 2),
        ChatMessage.assistant('first final', seq: 2),
      ];

      insertChatMessageInDisplayOrder(
        messages,
        ChatMessage.user('second task', seq: 2),
      );

      expect(messages.map((m) => m.text), [
        'first task',
        'first activity',
        'first final',
        'second task',
      ]);
    });
  });

  group('normalizeChatMessagesForStableDisplay', () {
    test('preserves backend order for duplicate seq turn-boundary rows', () {
      final messages = <ChatMessage>[
        ChatMessage.user('first task', seq: 1),
        ChatMessage.assistant('first activity', seq: 2),
        ChatMessage.assistant('first final', seq: 2),
        ChatMessage.user('second task', seq: 2),
        ChatMessage.assistant('second final', seq: 3),
      ];

      normalizeChatMessagesForStableDisplay(messages);

      expect(messages.map((m) => m.text), [
        'first task',
        'first activity',
        'first final',
        'second task',
        'second final',
      ]);
    });
    test('preserves backend order for sequenced assistant before later legacy user',
        () {
      final base = DateTime.utc(2026, 1, 1, 12);
      final messages = <ChatMessage>[
        ChatMessage.user(
          'first task',
          seq: 1,
          startedAt: base,
          hasChronologyTimestamp: true,
        ),
        ChatMessage.assistant(
          'first answer',
          seq: 2,
          startedAt: base.add(const Duration(seconds: 1)),
          hasChronologyTimestamp: true,
        ),
        // Legacy/unhydrated prompt with no seq and no authoritative prompt
        // timestamp. Desktop used to blindly swap this above the assistant just
        // because the assistant had seq and the user did not, while the web UI
        // kept the backend transcript order.
        ChatMessage.user(
          'second task',
          seq: 0,
          startedAt: base.add(const Duration(seconds: 2)),
          hasChronologyTimestamp: false,
        ),
      ];

      normalizeChatMessagesForStableDisplay(messages);

      expect(messages.map((m) => m.text), [
        'first task',
        'first answer',
        'second task',
      ]);
    });

    test('repairs sequenced assistant before user only with prompt chronology',
        () {
      final base = DateTime.utc(2026, 1, 1, 12);
      final messages = <ChatMessage>[
        ChatMessage.assistant(
          'answer',
          seq: 2,
          startedAt: base.add(const Duration(seconds: 10)),
          hasChronologyTimestamp: true,
        ),
        ChatMessage.user(
          'prompt',
          seq: 0,
          startedAt: base,
          hasChronologyTimestamp: true,
        ),
      ];

      normalizeChatMessagesForStableDisplay(messages);

      expect(messages.map((m) => m.text), ['prompt', 'answer']);
    });
  });

  group('ConversationFeedController ordering', () {
    test(
        'orders mixed seq messages by chronology when timestamps are authoritative',
        () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final base = DateTime.utc(2026, 1, 1, 12);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          ChatMessage.user(
            'old prompt',
            id: 'u1',
            seq: 1,
            startedAt: base,
            hasChronologyTimestamp: true,
          ),
          ChatMessage.assistant(
            'old answer',
            id: 'a1',
            seq: 2,
            startedAt: base.add(const Duration(seconds: 1)),
            hasChronologyTimestamp: true,
          ),
          // Some history/display-state projections can provide a real prompt
          // timestamp before the backend seq has been assigned/materialized.
          // This used to be left in raw page order, which could show a later
          // history answer before the main-chat user prompt.
          ChatMessage.assistant(
            'new answer',
            id: 'a2',
            seq: 4,
            startedAt: base.add(const Duration(seconds: 20)),
            hasChronologyTimestamp: true,
          ),
          ChatMessage.user(
            'new prompt',
            id: 'u2',
            seq: 0,
            startedAt: base.add(const Duration(seconds: 10)),
            hasChronologyTimestamp: true,
          ),
        ],
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'old prompt',
        'old answer',
        'new prompt',
        'new answer',
      ]);
    });

    test('preserves page order for sequenced assistant before later legacy user',
        () {
      final controller = ConversationFeedController(conversationId: 'chat-legacy');
      final base = DateTime.utc(2026, 1, 1, 12);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-legacy',
        messages: [
          ChatMessage.user(
            'first task',
            id: 'u1',
            seq: 1,
            startedAt: base,
            hasChronologyTimestamp: true,
          ),
          ChatMessage.assistant(
            'first answer',
            id: 'a1',
            seq: 2,
            startedAt: base.add(const Duration(seconds: 1)),
            hasChronologyTimestamp: true,
          ),
          ChatMessage.user(
            'second task',
            id: 'u2',
            seq: 0,
            startedAt: base.add(const Duration(seconds: 2)),
            hasChronologyTimestamp: false,
          ),
        ],
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'first task',
        'first answer',
        'second task',
      ]);
    });
  });

  group('ChatDisplayState vLLM active turn display', () {
    test('keeps retained tool activity above live streaming text', () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-vllm',
        'running': true,
        'provider': 'vllm',
        'messages': [
          {
            'role': 'user',
            'text': 'run old task',
            'id': 'user-old',
            'seq': 1,
            'promptCreatedAt': '2026-01-01T00:00:01.000Z',
          },
          {
            'role': 'assistant',
            'text': 'old answer',
            'id': 'assistant-old',
            'seq': 2,
            'createdAt': '2026-01-01T00:00:02.000Z',
          },
          {
            'role': 'user',
            'text': 'run current task',
            'id': 'user-current',
            'seq': 10,
            'promptCreatedAt': '2026-01-01T00:01:00.000Z',
          },
        ],
        'activeTurn': {
          'seq': 2,
          'status': 'running',
          'text': 'live streaming answer',
          'createdAt': '2026-01-01T00:01:01.000Z',
          'activityPaging': {
            'hasOlderActivity': true,
            'olderActivityCursor': 'cursor-1',
            'activityPageSize': 8,
          },
          'activity': [
            {
              'role': 'assistant',
              'id': 'current-tool-activity',
              'seq': 11,
              'createdAt': '2026-01-01T00:01:02.000Z',
              'elements': [
                {
                  'kind': 'tool',
                  'createdAt': '2026-01-01T00:01:02.000Z',
                  'tool': {
                    'id': 'call-current',
                    'name': 'Bash',
                    'input': '{"cmd":"pwd"}',
                    'output': '/repo',
                    'running': false,
                  },
                },
              ],
              'tools': [
                {
                  'id': 'call-current',
                  'name': 'Bash',
                  'input': '{"cmd":"pwd"}',
                  'output': '/repo',
                  'running': false,
                },
              ],
            },
          ],
        },
      });

      final conversation = state.toChatConversation();

      expect(conversation.messages.map((message) => message.text), [
        'run old task',
        'old answer',
        'run current task',
        contains('live streaming answer'),
      ]);
      final active = conversation.messages.last;
      expect(active, same(conversation.activeAssistant));
      expect(active.usesVLLMConversationDisplay, isTrue);
      final displayKinds = active.displayElements
          .map((element) => element.kind)
          .toList(growable: false);
      expect(displayKinds, [
        ConversationElementKind.tool,
        ConversationElementKind.text,
      ]);
      expect(active.displayElements.last.text, 'live streaming answer');
      expect(active.pagedActivity?.items.map((element) => element.kind), [
        ConversationElementKind.tool,
      ]);
    });
  });

  group('orderProjectChatMessagesForDisplay', () {
    test('sorts by seq when all messages have non-zero seq', () {
      // Deliberately provide out-of-order seqs to confirm sorting.
      final base = DateTime.utc(2024, 1, 1);
      final messages = [
        ProjectChatMessage(
          role: 'assistant',
          text: 'c',
          seq: 3,
          createdAt: base.add(const Duration(seconds: 3)),
        ),
        ProjectChatMessage(
          role: 'user',
          text: 'a',
          seq: 1,
          createdAt: base.add(const Duration(seconds: 1)),
        ),
        ProjectChatMessage(
          role: 'assistant',
          text: 'b',
          seq: 2,
          createdAt: base.add(const Duration(seconds: 2)),
        ),
      ];
      final ordered = orderProjectChatMessagesForDisplay(messages);
      expect(ordered.map((m) => m.text), ['a', 'b', 'c']);
    });

    test('sorts mixed seq history by real chronology timestamps', () {
      final base = DateTime.utc(2024, 1, 1);
      final messages = [
        ProjectChatMessage(
          role: 'assistant',
          text: 'second',
          seq: 5,
          createdAt: base.add(const Duration(seconds: 2)),
        ),
        ProjectChatMessage(
          role: 'user',
          text: 'first',
          seq: 0,
          createdAt: base.add(const Duration(seconds: 1)),
        ),
        ProjectChatMessage(
          role: 'user',
          text: 'third',
          seq: 0,
          createdAt: base.add(const Duration(seconds: 3)),
        ),
      ];
      final ordered = orderProjectChatMessagesForDisplay(messages);
      expect(ordered.map((m) => m.text), ['first', 'second', 'third']);
    });

    test('preserves backend order when mixed seq rows have no real timestamps',
        () {
      final messages = [
        ProjectChatMessage(role: 'user', text: 'first', seq: 0),
        ProjectChatMessage(role: 'assistant', text: 'second', seq: 5),
        ProjectChatMessage(role: 'user', text: 'third', seq: 0),
      ];
      final ordered = orderProjectChatMessagesForDisplay(messages);
      // No timestamp sort is applied because these createdAt values are local
      // constructor fallbacks, not persisted chronology metadata.
      expect(ordered.map((m) => m.text), ['first', 'second', 'third']);
    });

    test(
        'same-seq vLLM final and tool activity coalesce into one assistant turn',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-vllm',
        'provider': 'vllm',
        'messages': [
          {
            'role': 'user',
            'text': 'run a command',
            'id': 'msg-user',
            'seq': 1,
            'promptCreatedAt': '2026-01-01T00:00:01.000Z',
          },
          {
            'role': 'assistant',
            'text': 'final answer',
            'id': 'msg-final',
            'seq': 2,
            'createdAt': '2026-01-01T00:00:04.000Z',
          },
          {
            'role': 'assistant',
            'id': 'msg-tool',
            'seq': 2,
            'createdAt': '2026-01-01T00:00:02.000Z',
            'elements': [
              {
                'kind': 'tool',
                'createdAt': '2026-01-01T00:00:02.000Z',
                'tool': {
                  'id': 'call-1',
                  'name': 'Bash',
                  'input': '{"cmd":"pwd"}',
                  'output': '/tmp/project',
                  'running': false,
                },
              },
            ],
            'tools': [
              {
                'id': 'call-1',
                'name': 'Bash',
                'input': '{"cmd":"pwd"}',
                'output': '/tmp/project',
                'running': false,
              },
            ],
          },
        ],
      }).toChatConversation();

      expect(conversation.messages, hasLength(2));
      expect(conversation.messages.map((message) => message.role), [
        MessageRole.user,
        MessageRole.assistant,
      ]);
      final assistant = conversation.messages.last;
      expect(assistant.text, 'final answer');
      expect(assistant.tools, hasLength(1));
      expect(
        assistant.elements
            .where((element) => element.kind == ConversationElementKind.tool),
        hasLength(1),
      );
    });

    test('ProjectChatMessage.fromJson parses id and seq', () {
      final msg = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'hello',
        'id': 'msg-abc123',
        'seq': 42,
        'createdAt': '2024-01-01T00:00:00.000Z',
      });
      expect(msg.id, 'msg-abc123');
      expect(msg.seq, 42);
      expect(msg.role, 'user');
      expect(msg.createdAt.toUtc(), DateTime.utc(2024, 1, 1));
    });

    test('ProjectChatMessage.fromJson parses prompt date-time aliases', () {
      final msg = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'new prompt',
        'userPromptCreatedAtMs': 1706745600000,
      });
      expect(msg.createdAt.toUtc(), DateTime.utc(2024, 2, 1));
    });

    test(
        'ProjectChatMessage.fromJson parses alternate user prompt text aliases',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-aliases',
        'messages': [
          {
            'role': 'user',
            'displayText': 'prompt from displayText',
            'createdAt': '2024-02-01T00:00:03.000Z',
          },
          {
            'role': 'assistant',
            'response': 'answer from response',
            'createdAt': '2024-02-01T00:00:04.000Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'prompt from displayText',
        'answer from response',
      ]);
      expect(conversation.userCount, 1);
    });

    test(
        'generic user row createdAt does not override backend transcript order',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-row-timestamp',
        'messages': [
          {
            'role': 'user',
            'text': 'actual prompt',
            // Some stores write the user row after the assistant row, so this is
            // not safe chronology metadata unless a prompt-specific timestamp
            // alias is present.
            'createdAt': '2024-02-01T00:00:03.000Z',
          },
          {
            'role': 'assistant',
            'text': 'assistant reply',
            'createdAt': '2024-02-01T00:00:02.000Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'actual prompt',
        'assistant reply',
      ]);
    });

    test(
        'prompt-specific timestamp still repairs legacy assistant-before-user rows',
        () {
      final messages = <ChatMessage>[
        ChatMessage.assistant(
          'assistant reply',
          startedAt: DateTime.utc(2024, 2, 1, 0, 0, 2),
        ),
      ];
      final prompt = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'user prompt',
        'user_prompt_created_at': '2024-02-01T00:00:01.000Z',
      }).toChatMessage();

      insertChatMessageInDisplayOrder(messages, prompt);

      expect(messages.map((m) => m.text), ['user prompt', 'assistant reply']);
    });

    test('user prompt timestamp wins over persisted row timestamp', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'messages': [
          {
            'role': 'assistant',
            'text': 'assistant reply',
            'createdAt': '2024-02-01T00:00:02.000Z',
          },
          {
            'role': 'user',
            'text': 'user prompt',
            // Storage row timestamp can be later than the assistant row. The UI
            // must still use the actual prompt time for chronological history.
            'createdAt': '2024-02-01T00:00:03.000Z',
            'user_prompt_created_at': '2024-02-01T00:00:01.000Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'user prompt',
        'assistant reply',
      ]);
    });

    test('mixed seq legacy assistant-before-user pair displays prompt first',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-mixed-legacy-inversion',
        'messages': [
          {
            'role': 'assistant',
            'text': 'assistant reply',
            'seq': 42,
            'createdAt': '2024-02-01T00:00:02.000Z',
          },
          {
            'role': 'user',
            'text': 'user prompt',
            // Legacy user row has no seq and only a row-write timestamp, which
            // can be later than the assistant reply.
            'createdAt': '2024-02-01T00:00:03.000Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'user prompt',
        'assistant reply',
      ]);
    });

    test('ProjectChatMessage.toChatMessage propagates id and seq', () {
      final msg =
          ProjectChatMessage(role: 'user', text: 'hi', id: 'msg-xyz', seq: 7);
      final chat = msg.toChatMessage();
      expect(chat.id, 'msg-xyz');
      expect(chat.seq, 7);
    });

    test('ProjectChatConversation retains bounded window metadata', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-window',
        'messages': [
          {'role': 'user', 'text': 'latest prompt', 'seq': 121},
          {'role': 'assistant', 'text': 'latest answer', 'seq': 122},
        ],
        'totalMessages': 300,
        'hasMoreBefore': true,
        'displayWindowFrom': 180,
        'displayWindowTo': 300,
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'latest prompt',
        'latest answer',
      ]);
      expect(conversation.hasMoreBefore, isTrue);
      expect(conversation.totalBackendMessages, 300);
    });

    test('user message with element-only text survives loaded history parsing',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-element-user',
        'messages': [
          {
            'role': 'user',
            'text': '',
            'seq': 1,
            'createdAt': '2024-02-01T00:00:01.000Z',
            'elements': [
              {'kind': 'text', 'text': 'element prompt'},
            ],
          },
          {
            'role': 'assistant',
            'text': 'answer',
            'seq': 2,
            'createdAt': '2024-02-01T00:00:02.000Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'element prompt',
        'answer',
      ]);
    });

    test(
        'chronological order: prompt-specific timestamp places user prompt before assistant reply even when seq disagrees',
        () {
      // Regression: backend seq can reflect append/write order rather than the
      // visible turn timeline, so an assistant reply persisted before the user
      // row gets a lower seq. When the user row carries an authoritative
      // promptCreatedAt (emitted by the Go backend), the UI must order the
      // prompt before the reply by timestamp.
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-chronology',
        'messages': [
          {
            'role': 'assistant',
            'text': 'first answer',
            'id': 'msg-assistant-1',
            'seq': 100,
            'createdAt': '2026-01-01T00:00:02.000Z',
          },
          {
            'role': 'user',
            'text': 'first prompt',
            'id': 'msg-user-1',
            'seq': 200,
            'createdAt': '2026-01-01T00:00:03.000Z',
            'promptCreatedAt': '2026-01-01T00:00:01.000Z',
          },
          {
            'role': 'user',
            'text': 'second prompt',
            'id': 'msg-user-2',
            'seq': 300,
            'createdAt': '2026-01-01T00:00:05.000Z',
            'promptCreatedAt': '2026-01-01T00:00:04.000Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((m) => m.text), [
        'first prompt',
        'first answer',
        'second prompt',
      ]);
      expect(
        chatMessageOrderSummary(conversation.messages).inDisplayOrder,
        isTrue,
      );
    });
  });
  group('reconcileRefreshedChatInPlace', () {
    RuntimeTool tool({required String id, bool running = true}) {
      return RuntimeTool(
        id: id,
        name: 'Bash',
        input: 'pwd',
        output: '',
        isError: false,
        running: running,
      );
    }

    test(
        'preserves live active assistant element order after background refresh',
        () {
      final live = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final user = ChatMessage.user('Do it', seq: 1);
      final active = ChatMessage.assistant('', turnDone: false, seq: 2)
        ..appendText('Before tool. ')
        ..upsertTool(tool(id: 'tool-1'))
        ..appendText('After tool.');
      live.messages.addAll([user, active]);
      live.activeAssistant = active;

      final refreshed = ChatConversation(
        id: 'chat-1',
        title: 'Chat',
        totalBackendMessages: 2,
      )..busy = true;
      refreshed.messages.add(ChatMessage.user('Do it', seq: 1));
      final refreshedActive = ChatMessage.assistant('', turnDone: false, seq: 2)
        ..appendText('Before tool. After tool. More text.')
        ..upsertTool(tool(id: 'tool-1'));
      refreshed.messages.add(refreshedActive);
      refreshed.activeAssistant = refreshedActive;

      final resolved = reconcileRefreshedChatInPlace(
        live,
        refreshed,
        backendRunning: true,
      );

      expect(identical(resolved, live), isTrue);
      expect(identical(resolved.activeAssistant, active), isTrue);
      expect(
        active.displayElements.map((element) => element.kind),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(active.text, 'Before tool. \nAfter tool. More text.');
      expect(active.turnDone, isFalse);
    });

    test(
        'preserves live element order when refreshed state is a partial window',
        () {
      final live = ChatConversation(id: 'chat-2', title: 'Chat')..busy = true;
      live.messages.add(ChatMessage.user('Earlier', seq: 1));
      live.messages.add(ChatMessage.assistant('Earlier answer', seq: 2));
      live.messages.add(ChatMessage.user('Do it', seq: 3));
      final active = ChatMessage.assistant('', turnDone: false, seq: 4)
        ..appendText('Before tool. ')
        ..upsertTool(tool(id: 'tool-2'))
        ..appendText('After tool.');
      live.messages.add(active);
      live.activeAssistant = active;

      final refreshed = ChatConversation(
        id: 'chat-2',
        title: 'Chat',
        hasMoreBefore: true,
        totalBackendMessages: 4,
      )..busy = true;
      final refreshedActive = ChatMessage.assistant('', turnDone: false, seq: 4)
        ..appendText('Before tool. After tool. More text.')
        ..upsertTool(tool(id: 'tool-2'));
      refreshed.messages.add(refreshedActive);
      refreshed.activeAssistant = refreshedActive;

      reconcileRefreshedChatInPlace(live, refreshed, backendRunning: true);

      expect(identical(live.activeAssistant, active), isTrue);
      expect(live.messages.length, 4);
      expect(
        active.displayElements.map((element) => element.kind),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(active.text, 'Before tool. \nAfter tool. More text.');
    });

    test('keeps refreshed id-less event-seq active turn after current prompt',
        () {
      final base = DateTime.utc(2024, 4, 1);
      final live = ChatConversation(id: 'chat-refresh-event-seq', title: 'Chat')
        ..busy = true;
      live.messages.add(ChatMessage.user(
        'first prompt',
        seq: 1,
        startedAt: base.add(const Duration(seconds: 1)),
      ));
      live.messages.add(ChatMessage.assistant(
        'older assistant with tool call',
        id: 'older-assistant',
        seq: 2,
        startedAt: base.add(const Duration(seconds: 2)),
      )..upsertTool(tool(id: 'old-tool', running: false)));
      live.messages.add(ChatMessage.user(
        'current prompt',
        seq: 3,
        startedAt: base.add(const Duration(seconds: 3)),
      ));

      final refreshed = ChatConversation(
        id: 'chat-refresh-event-seq',
        title: 'Chat',
        totalBackendMessages: 4,
      )..busy = true;
      refreshed.messages.addAll(List<ChatMessage>.from(live.messages));
      final refreshedActive = ChatMessage.assistant(
        'current live answer',
        // This collides with the older assistant row, but represents an event
        // seq from display-state rather than a persisted message seq.
        seq: 2,
        turnDone: false,
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 4),
      );
      refreshed.activeAssistant = refreshedActive;

      reconcileRefreshedChatInPlace(live, refreshed, backendRunning: true);

      expect(live.messages.map((message) => message.text), [
        'first prompt',
        'older assistant with tool call',
        'current prompt',
        'current live answer',
      ]);
      expect(live.messages[1].id, 'older-assistant');
      expect(live.messages[1].seq, 2);
      expect(live.activeAssistant, same(live.messages.last));
      expect(live.activeAssistant!.seq, 0);
      expect(live.activeAssistant!.turnDone, isFalse);
    });

    test(
        'preserves hydrated user prompt when assistant-only refresh window replaces chat',
        () {
      final hydrated = ChatConversation(id: 'chat-user-drop', title: 'Chat');
      hydrated.messages.add(ChatMessage.user(
        'Please implement the dashboard filters',
        id: 'msg-user-1',
        seq: 1,
        startedAt: DateTime.utc(2024, 5, 1),
      ));
      hydrated.messages.add(ChatMessage.assistant(
        'Working on the dashboard filters',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.utc(2024, 5, 1, 0, 0, 1),
      ));

      final refreshed = ChatConversation(
        id: 'chat-user-drop',
        title: 'Chat',
        hasMoreBefore: true,
        totalBackendMessages: 2,
      )..busy = true;
      final refreshedActive = ChatMessage.assistant(
        'Working on the dashboard filters with live progress',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.utc(2024, 5, 1, 0, 0, 1),
      );
      refreshed.messages.add(refreshedActive);
      refreshed.activeAssistant = refreshedActive;

      reconcileRefreshedChatInPlace(hydrated, refreshed, backendRunning: true);

      expect(hydrated.messages.map((message) => message.text), [
        'Please implement the dashboard filters',
        'Working on the dashboard filters with live progress',
      ]);
      expect(hydrated.messages.first.role, MessageRole.user);
      expect(hydrated.messages.first.id, 'msg-user-1');
      expect(hydrated.activeAssistant, same(hydrated.messages.last));
    });

    test(
        'running vllm reasoning-only active turn is deduped against persisted assistant',
        () {
      // A running vLLM turn streams <think> reasoning before any answer text.
      // The live active assistant is the streamed id-less row (id='', seq=0)
      // carrying that reasoning, while the display-state refresh also projects a
      // persisted assistant row (real id/seq) with overlapping reasoning. They
      // must collapse into a single row instead of rendering duplicate assistant
      // + turn-activity blocks when the background chat is reopened.
      final live = ChatConversation(id: 'chat-vllm-dedupe', title: 'Chat')
        ..busy = true;
      live.messages.add(ChatMessage.user('current prompt', seq: 1));
      final active = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 5),
      )..appendReasoning('Let me think about this step by step');
      live.messages.add(active);
      live.activeAssistant = active;

      final refreshed = ChatConversation(
        id: 'chat-vllm-dedupe',
        title: 'Chat',
        totalBackendMessages: 3,
      )..busy = true;
      refreshed.messages.add(ChatMessage.user('current prompt', seq: 1));
      final persistedAssistant = ChatMessage.assistant(
        '',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 5),
      )..appendReasoning('Let me think about this');
      refreshed.messages.add(persistedAssistant);
      // The id-less active projection the display state inserts alongside the
      // persisted row; its reasoning is a longer version of the persisted one.
      final activeProjection = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 5),
      )..appendReasoning('Let me think about this step by step');
      refreshed.messages.add(activeProjection);
      refreshed.activeAssistant = activeProjection;

      reconcileRefreshedChatInPlace(live, refreshed, backendRunning: true);

      final assistantRows = live.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistantRows, hasLength(1));
      expect(live.activeAssistant, same(assistantRows.single));
      expect(live.activeAssistant!.turnDone, isFalse);
    });

    test('repeated running display refresh does not duplicate active turn', () {
      final live = ChatConversation(id: 'chat-repeat-refresh', title: 'Chat')
        ..busy = true;
      live.messages.add(ChatMessage.user('current prompt', seq: 1));
      final active = ChatMessage.assistant(
        'partial answer',
        id: 'assistant-live',
        seq: 2,
        turnDone: false,
      );
      live.messages.add(active);
      live.activeAssistant = active;

      ChatConversation refreshed(String text) {
        final chat = ChatConversation(id: 'chat-repeat-refresh', title: 'Chat')
          ..busy = true;
        chat.messages.add(ChatMessage.user('current prompt', seq: 1));
        final refreshedActive = ChatMessage.assistant(
          text,
          id: 'assistant-live',
          seq: 2,
          turnDone: false,
        );
        chat.messages.add(refreshedActive);
        chat.activeAssistant = refreshedActive;
        return chat;
      }

      reconcileRefreshedChatInPlace(
        live,
        refreshed('partial answer plus more'),
        backendRunning: true,
      );
      reconcileRefreshedChatInPlace(
        live,
        refreshed('partial answer plus more again'),
        backendRunning: true,
      );

      final assistantRows = live.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistantRows, hasLength(1));
      expect(live.activeAssistant, same(assistantRows.single));
      expect(live.messages.map((message) => message.text), [
        'current prompt',
        'partial answer plus more again',
      ]);
      expect(live.activeAssistant!.turnDone, isFalse);
    });

    test('replaces optimistic turn pair with persisted backend messages', () {
      final live = ChatConversation(id: 'chat-3', title: 'Chat')..busy = true;
      final optimisticUser = ChatMessage.user(
        'Build the thing',
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 10),
      );
      final optimisticAssistant = ChatMessage.assistant(
        '',
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 11),
        turnDone: false,
      )..appendText('Working');
      live.messages.addAll([optimisticUser, optimisticAssistant]);
      live.activeAssistant = optimisticAssistant;

      final refreshed = ChatConversation(id: 'chat-3', title: 'Chat')
        ..busy = true;
      final persistedUser = ChatMessage.user(
        'Build the thing',
        id: 'msg-user-1',
        seq: 1,
        startedAt: DateTime.utc(2024, 4, 1),
      );
      final persistedAssistant = ChatMessage.assistant(
        'Working',
        id: 'msg-assistant-1',
        seq: 2,
        startedAt: DateTime.utc(2024, 4, 1, 0, 0, 1),
        turnDone: false,
      );
      refreshed.messages.addAll([persistedUser, persistedAssistant]);
      refreshed.activeAssistant = persistedAssistant;

      reconcileRefreshedChatInPlace(live, refreshed, backendRunning: true);

      expect(live.messages, hasLength(2));
      expect(live.messages.map((message) => message.id), [
        'msg-user-1',
        'msg-assistant-1',
      ]);
      expect(live.messages.map((message) => message.seq), [1, 2]);
      expect(identical(live.activeAssistant, optimisticAssistant), isTrue);
      expect(live.activeAssistant!.id, 'msg-assistant-1');
      expect(live.activeAssistant!.seq, 2);
    });
  });

  group('Badger KV history hydration into main chat conversation', () {
    Map<String, dynamic> badgerMessage({
      required String role,
      required String text,
      required int seq,
      String id = '',
      String createdAt = '2024-03-01T00:00:00.000Z',
      String reasoning = '',
      List<Map<String, dynamic>> elements = const [],
      List<Map<String, dynamic>> tools = const [],
      List<Map<String, dynamic>> attachments = const [],
    }) {
      return {
        'role': role,
        'text': text,
        'id': id.isEmpty ? 'msg-$seq' : id,
        'seq': seq,
        'createdAt': createdAt,
        if (reasoning.isNotEmpty) 'reasoning': reasoning,
        if (elements.isNotEmpty) 'elements': elements,
        if (tools.isNotEmpty) 'tools': tools,
        if (attachments.isNotEmpty) 'attachments': attachments,
      };
    }

    Map<String, dynamic> badgerDisplayState({
      String chatId = 'chat-badger',
      String workspaceRoot = '/workspace/project',
      bool running = false,
      String status = 'ready',
      int loadedThroughSeq = 0,
      bool truncated = false,
      int omittedMessages = 0,
      int? metricMessageCount,
      required List<Map<String, dynamic>> messages,
      Map<String, dynamic>? activeTurn,
    }) {
      return {
        'chatId': chatId,
        'workspaceRoot': workspaceRoot,
        'running': running,
        'status': status,
        'loadedThroughSeq': loadedThroughSeq,
        'truncated': truncated,
        'omittedMessages': omittedMessages,
        'metrics': {'messageCount': metricMessageCount ?? messages.length},
        'messages': messages,
        if (activeTurn != null) 'activeTurn': activeTurn,
      };
    }

    ChatConversation hydrateMainChatFromBadgerJson(
      Map<String, dynamic> json, {
      String title = 'Badger chat',
    }) {
      return ChatDisplayState.fromJson(json).toChatConversation(title: title);
    }

    test('1 loads user and assistant rows into the active main chat surface',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'user', text: 'hello from badger', seq: 1),
        badgerMessage(role: 'assistant', text: 'hello in main chat', seq: 2),
      ]));

      expect(chat.id, 'chat-badger');
      expect(chat.workspacePath, '/workspace/project');
      expect(chat.messages.map((m) => m.text), [
        'hello from badger',
        'hello in main chat',
      ]);
      expect(chat.busy, isFalse);
      expect(chat.status, 'ready');
    });

    test('2 sorts rotated Badger segments by seq before display', () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'assistant', text: 'answer two', seq: 4),
        badgerMessage(role: 'user', text: 'question one', seq: 1),
        badgerMessage(role: 'assistant', text: 'answer one', seq: 2),
        badgerMessage(role: 'user', text: 'question two', seq: 3),
      ]));

      expect(chat.messages.map((m) => m.text), [
        'question one',
        'answer one',
        'question two',
        'answer two',
      ]);
      expect(chatMessageOrderSummary(chat.messages).inDisplayOrder, isTrue);
    });

    test('3 preserves legacy Badger array order when any seq is missing', () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'user', text: 'legacy first', seq: 0),
        badgerMessage(role: 'assistant', text: 'legacy second', seq: 7),
        badgerMessage(role: 'user', text: 'legacy third', seq: 0),
      ]));

      expect(chat.messages.map((m) => m.text), [
        'legacy first',
        'legacy second',
        'legacy third',
      ]);
      expect(chatMessageOrderSummary(chat.messages).mixedSequenced, isTrue);
    });

    test('4 filters empty Badger rows so only displayable messages render', () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'user', text: 'visible prompt', seq: 1),
        badgerMessage(role: 'assistant', text: '   ', seq: 2),
        badgerMessage(role: 'assistant', text: 'visible answer', seq: 3),
      ]));

      expect(chat.messages.map((m) => m.text.trim()), [
        'visible prompt',
        'visible answer',
      ]);
      expect(chat.messageCount, 2);
    });

    test('5 preserves backend message ids and seqs for later refresh matching',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'user', text: 'prompt', seq: 11, id: 'badger-u'),
        badgerMessage(
            role: 'assistant', text: 'answer', seq: 12, id: 'badger-a'),
      ], loadedThroughSeq: 12));

      expect(chat.messages.map((m) => m.id), ['badger-u', 'badger-a']);
      expect(chat.messages.map((m) => m.seq), [11, 12]);
      expect(chatMessageOrderSummary(chat.messages).allSequenced, isTrue);
    });

    test('6 maps truncated Badger window metadata to load-earlier state', () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        truncated: true,
        omittedMessages: 8,
        metricMessageCount: 10,
        messages: [
          badgerMessage(role: 'user', text: 'latest prompt', seq: 9),
          badgerMessage(role: 'assistant', text: 'latest answer', seq: 10),
        ],
      ));

      expect(chat.hasMoreBefore, isTrue);
      expect(chat.totalBackendMessages, 10);
      expect(chat.messages.map((m) => m.seq), [9, 10]);
    });

    test('7 uses Badger history to compute sidebar title and preview correctly',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'assistant', text: 'preface', seq: 1),
        badgerMessage(
            role: 'user', text: 'Implement the settings page', seq: 2),
        badgerMessage(
            role: 'assistant', text: 'Settings page implemented', seq: 3),
      ]));

      expect(chat.resolvedTitle, 'Implement the settings page');
      expect(chat.preview, 'Settings page implemented');
      expect(ProjectChatHistoryItem.fromChat(chat, active: true).preview,
          'Settings page implemented');
    });

    test('8 preserves assistant reasoning from Badger payload for display', () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(messages: [
        badgerMessage(role: 'user', text: 'explain', seq: 1),
        badgerMessage(
          role: 'assistant',
          text: 'final answer',
          reasoning: 'private chain summary',
          seq: 2,
        ),
      ]));

      final assistant = chat.messages.last;
      expect(assistant.role, MessageRole.assistant);
      expect(assistant.text, 'final answer');
      expect(assistant.reasoningText, 'private chain summary');
    });

    test(
        '9 merges running active turn from Badger display state into main chat',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'working',
        messages: [
          badgerMessage(role: 'user', text: 'build it', seq: 1),
        ],
        activeTurn: badgerMessage(
          role: 'assistant',
          text: 'building now',
          seq: 2,
          id: 'active-assistant',
        ),
      ));

      expect(chat.busy, isTrue);
      expect(chat.status, 'working');
      expect(chat.activeAssistant, isNotNull);
      expect(chat.messages.map((m) => m.text), ['build it', 'building now']);
      expect(chat.messages.last.turnDone, isFalse);
    });

    test(
        '10 suppresses worked status when hydrating background running display state',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'build it', seq: 1),
          badgerMessage(
            role: 'assistant',
            text: 'persisted partial',
            seq: 2,
            id: 'assistant-id',
          ),
        ],
        activeTurn: {
          'id': 'assistant-id',
          'seq': 2,
          'text': 'persisted partial plus live text',
          'status': 'Worked for 8s',
        },
      ));

      expect(chat.messages, hasLength(2));
      expect(chat.activeAssistant, same(chat.messages.last));
      expect(chat.messages.last.text, 'persisted partial plus live text');
      expect(chat.messages.last.activity, isEmpty);
      expect(chat.messages.last.turnDone, isFalse);
    });

    test('10c merges id-less vLLM active turn with latest persisted assistant',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'build it', seq: 1),
          badgerMessage(
            role: 'assistant',
            text: 'persisted tool transcript',
            seq: 2,
            id: 'persisted-assistant',
            elements: [
              {
                'kind': 'tool',
                'tool': {
                  'id': 'call-persisted',
                  'name': 'bash',
                  'input':
                      '{"command":"git status --short","allowedMounts":["/workspace"]}',
                  'output': '',
                  'running': true,
                },
              },
            ],
            tools: [
              {
                'id': 'call-persisted',
                'name': 'bash',
                'input':
                    '{"command":"git status --short","allowedMounts":["/workspace"]}',
                'output': '',
                'running': true,
              },
            ],
          ),
        ],
        activeTurn: {
          // vLLM display state can omit the persisted message id and carry an
          // event seq instead of the assistant message seq. The overlapping
          // tool call identifies this as the same latest running turn, so it
          // must not render as a second "Working for ..." assistant row.
          'seq': 42,
          'text': 'active projection text',
          'status': 'Working',
          'tools': [
            {
              'id': 'call-active',
              'name': 'bash',
              'input':
                  '{\n  "allowedMounts": ["/workspace"],\n  "command" : "git status --short"\n}',
              'output': '',
              'running': true,
            },
          ],
        },
      ));

      expect(chat.messages, hasLength(2));
      expect(chat.activeAssistant, same(chat.messages.last));
      expect(chat.messages.last.id, 'persisted-assistant');
      expect(chat.messages.last.seq, 2);
      expect(chat.messages.last.turnDone, isFalse);
      expect(
        chat.messages.where((message) => message.role == MessageRole.assistant),
        hasLength(1),
      );
      expect(chat.messages.last.activity, 'Working');
      expect(chat.messages.last.tools, hasLength(1));
      expect(chat.messages.last.tools.values.single.id, 'call-persisted');
    });

    test('10b worked-only active turn does not create an assistant message',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'build it', seq: 1),
        ],
        activeTurn: {
          'id': 'assistant-id',
          'seq': 2,
          'status': 'Worked for 8s',
        },
      ));

      expect(chat.messages, hasLength(1));
      expect(chat.messages.single.role, MessageRole.user);
      expect(chat.activeAssistant, isNull);
    });

    test(
        '11 switching back to background running chat keeps prompt and live assistant stable',
        () {
      final live = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'build it', seq: 1),
        ],
        activeTurn: badgerMessage(
          role: 'assistant',
          text: 'Before tool. ',
          seq: 2,
          id: 'active-assistant',
        ),
      ));
      final liveActive = live.activeAssistant!;
      liveActive.upsertTool(RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: 'pwd',
        output: '',
        isError: false,
        running: true,
      ));
      liveActive.appendText('After tool.');

      final refreshed = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(
            role: 'assistant',
            text: 'Before tool. After tool. More background text.',
            seq: 1,
            id: 'active-assistant',
          ),
          badgerMessage(
            role: 'user',
            text: 'build it',
            seq: 2,
            createdAt: '2024-03-01T00:00:00.001Z',
          ),
        ],
        activeTurn: badgerMessage(
          role: 'assistant',
          text: 'Before tool. After tool. More background text.',
          seq: 1,
          id: 'active-assistant',
        ),
      ));

      final resolved = reconcileRefreshedChatInPlace(
        live,
        refreshed,
        backendRunning: true,
      );

      expect(identical(resolved, live), isTrue);
      expect(live.busy, isTrue);
      expect(live.activeAssistant, isNotNull);
      expect(
          live.messages.where((m) => m.role == MessageRole.user), hasLength(1));
      expect(live.messages.map((m) => m.text), [
        'build it',
        'Before tool. \nAfter tool. More background text.',
      ]);
      expect(
        liveActive.displayElements.map((element) => element.kind),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(liveActive.turnDone, isFalse);
    });
    test('12 active turn ids from display state bind to persisted row', () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'prompt', seq: 1),
          badgerMessage(
            role: 'assistant',
            text: 'persisted partial',
            seq: 0,
            id: 'assistant-id',
          ),
        ],
        activeTurn: {
          'id': 'assistant-id',
          'text': 'persisted partial plus live text',
          'status': 'running',
        },
      ));

      expect(chat.messages, hasLength(2));
      expect(chat.activeAssistant, same(chat.messages.last));
      expect(chat.messages.last.id, 'assistant-id');
      expect(chat.messages.last.text, 'persisted partial plus live text');
      expect(chat.messages.last.turnDone, isFalse);
    });

    test(
        '13 binds id-less active turn event seq to latest persisted assistant row',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'background prompt', seq: 1),
          badgerMessage(
            role: 'assistant',
            text: 'partial answer',
            seq: 2,
            id: 'persisted-assistant',
          ),
        ],
        activeTurn: {
          // Backend active turn seq is an event seq here, not the persisted
          // assistant message seq. It also has no message id yet. The UI must
          // merge it into the latest persisted assistant instead of inserting a
          // duplicate assistant message ordered by seq 99.
          'seq': 99,
          'text': 'partial answer plus resumed background text',
          'status': 'running',
        },
      ));

      expect(chat.messages, hasLength(2));
      expect(chat.messages.map((m) => m.role), [
        MessageRole.user,
        MessageRole.assistant,
      ]);
      expect(chat.messages.last.id, 'persisted-assistant');
      expect(chat.messages.last.seq, 2);
      expect(chat.activeAssistant, same(chat.messages.last));
      expect(
        chat.messages.last.text,
        'partial answer plus resumed background text',
      );
      expect(chat.messages.last.turnDone, isFalse);
    });
    test(
        '14 id-less active turn event seq does not bind to older assistant row',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'first prompt', seq: 1),
          badgerMessage(
            role: 'assistant',
            text: 'first assistant with tool call',
            seq: 2,
            id: 'older-assistant',
            elements: [
              {
                'kind': 'tool',
                'tool': {
                  'id': 'old-tool',
                  'name': 'bash',
                  'input': 'pwd',
                  'output': '.',
                  'running': false,
                },
              },
            ],
          ),
          badgerMessage(role: 'user', text: 'current prompt', seq: 3),
        ],
        activeTurn: {
          // This is an event seq, not the persisted assistant message seq. It
          // collides with the older assistant row above. The running projection
          // must render after the current prompt, not reopen/move the old row.
          'seq': 2,
          'text': 'current live streaming answer',
          'status': 'running',
        },
      ));

      expect(chat.messages, hasLength(4));
      expect(chat.messages.map((m) => m.text), [
        'first prompt',
        'first assistant with tool call',
        'current prompt',
        'current live streaming answer',
      ]);
      expect(chat.messages.map((m) => m.seq), [1, 2, 3, 0]);
      expect(chat.activeAssistant, same(chat.messages.last));
      expect(chat.activeAssistant!.id, isEmpty);
      expect(chat.activeAssistant!.turnDone, isFalse);
      expect(chat.messages[1].turnDone, isTrue);
    });
    test(
        '14b status-only id-less active turn does not reveal older assistant row',
        () {
      final chat = hydrateMainChatFromBadgerJson(badgerDisplayState(
        running: true,
        status: 'running',
        messages: [
          badgerMessage(role: 'user', text: 'first prompt', seq: 1),
          badgerMessage(
            role: 'assistant',
            text: 'old completed answer',
            seq: 2,
            id: 'older-assistant',
          ),
          badgerMessage(role: 'user', text: 'current prompt', seq: 3),
        ],
        activeTurn: {
          // The backend can report only live activity/status before the current
          // assistant has emitted text. Its seq may be an event seq colliding
          // with an older persisted assistant. Reopening/switching to this
          // running chat must not mark the old answer as the active assistant,
          // because that triggers the UI's latest-assistant reveal effects on
          // the wrong row.
          'seq': 2,
          'status': 'running',
        },
      ));

      expect(chat.messages, hasLength(4));
      expect(chat.messages.map((m) => m.text), [
        'first prompt',
        'old completed answer',
        'current prompt',
        '',
      ]);
      expect(chat.messages.map((m) => m.seq), [1, 2, 3, 0]);
      expect(chat.messages[1].turnDone, isTrue);
      expect(chat.activeAssistant, same(chat.messages.last));
      expect(chat.activeAssistant!.activity, 'running');
      expect(chat.activeAssistant!.turnDone, isFalse);
    });
  });

  group('internal workflow prompt display filtering', () {
    test('hides dynamic system prompt leaks from user display text', () {
      const leaked = '__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__\n'
          'Knowledge cutoff: 2024-06\nCurrent date: 2026-07-29';
      expect(chatTextIsInternalWorkflowPromptLeak(leaked), isTrue);
      expect(chatEndUserDisplayText(leaked), isEmpty);
    });

    test('hides backend-owned workflow skill prompts', () {
      const leaked = 'AutoByTaste: "Load and run AutoByTaste '
          'software-development skills vendored from github.com/obra/AutoByTaste."';
      expect(chatTextIsInternalWorkflowPromptLeak(leaked), isTrue);
      expect(chatEndUserDisplayText(leaked), isEmpty);
    });

    test('keeps slash workflow commands displayable', () {
      const command = '/gsd improve project quality';
      expect(chatTextIsInternalWorkflowPromptLeak(command), isFalse);
      expect(chatEndUserDisplayText(command), gsdWorkflowDisplayLabel);
    });
  });
}
