import Foundation

/// `async let` yerine kullanılan eşzamanlı istek. `async let` + `try?` sunucu ayrıntısında swift_task_dealloc ile
/// çöküyordu (SIGABRT, iOS ekran testi 52348026615). Burada istek ayrı bir görevdir: oluşturulunca hemen başlar,
/// `value` bekleyen görev iptal edilirse istek de iptal olur. Hata fırlatabilen yerde erken çıkışta kalan istekleri
/// durdurmak için `defer { x.cancel() }` yazılır (async let bunu kapsam sonunda kendisi yapardı).
struct Parallel<T: Sendable> {
    private let task: Task<T, Error>

    init(_ operation: @escaping @Sendable () async throws -> T) {
        task = Task { try await operation() }
    }

    var value: T {
        get async throws {
            let task = self.task
            return try await withTaskCancellationHandler {
                try await task.value
            } onCancel: {
                task.cancel()
            }
        }
    }

    func cancel() { task.cancel() }
}
